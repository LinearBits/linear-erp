package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// posSessionManageResource/Action is the permission that lets a user manage
// cashier sessions that are not their own (open for another cashier, close or
// adjust another cashier's till) and approve session exceptions. Managers and
// admins hold it through pos:admin; custom roles get it by permission, not by
// being named like a built-in role.
const (
	posSessionManageResource = "pos"
	posSessionManageAction   = plugincaps.ActionAdmin
)

// posSessionApproveAction lets a role (e.g. supervisor) approve session
// exceptions without pos:admin, which also covers devices, PINs and tenant
// POS security.
const posSessionApproveAction = plugincaps.ActionApprove

// approvalMustBeFromSomeoneElse is returned when the approval token's
// approver is the caller. Force-close treats that as a redundant PIN
// re-entry when the caller already has authority.
const approvalMustBeFromSomeoneElse = "an approval must come from someone other than the requester"

// canManageSessions reports whether the caller may manage other cashiers'
// sessions. It fails closed when no authorization provider is registered.
// The check is silent: a cashier heartbeat must not audit a predictable
// pos:admin deny every 90s while still owning their own till.
func (s *DefaultService) canManageSessions(ctx context.Context) bool {
	return s.authz.CheckPermission(
		plugincaps.WithSilentPermissionCheck(ctx),
		posSessionManageResource,
		posSessionManageAction,
	) == nil
}

// canApproveSessions reports whether the caller may approve session
// exceptions (pos:approve, e.g. a supervisor). Silent like canManageSessions.
func (s *DefaultService) canApproveSessions(ctx context.Context) bool {
	return s.authz.CheckPermission(
		plugincaps.WithSilentPermissionCheck(ctx),
		posSessionManageResource,
		posSessionApproveAction,
	) == nil
}

// sessionApprovalToken returns the server-minted approval token carried by a
// payload.
func sessionApprovalToken(payload map[string]any) string {
	return posSessionPayloadString(payload, "approval_token")
}

// verifySessionApproval consumes a server-minted manager approval token that
// was issued for want and returns the approver's user id. The approver must
// hold pos:approve or pos:admin and be neither the caller nor the session's
// cashier (cashierID, an employee id). No token yields ("", nil); a token that
// fails verification, was issued for another action/resource, or whose
// approver is not allowed is rejected, never silently ignored.
func (s *DefaultService) verifySessionApproval(ctx context.Context, token, cashierID string, want approval.Binding) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return "", err
	}
	claims, err := approval.Consume(ctx, token, scope.TenantID, scope.CompanyID, want, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return "", err
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.session.approval_token_rejected",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "pos.service.verifySessionApproval"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
		return "", apperr.Forbidden(approval.RefusalMessage(err))
	}
	approver := strings.TrimSpace(claims.ApproverUserID)
	if approver == "" || approver == strings.TrimSpace(scope.UserID) {
		return "", apperr.Forbidden(approvalMustBeFromSomeoneElse)
	}
	cashierUser, err := s.employeeUserID(ctx, cashierID)
	if err != nil {
		return "", err
	}
	if cashierUser != "" && approver == cashierUser {
		return "", apperr.Forbidden("the session's cashier cannot approve their own session")
	}
	allowed := false
	for _, action := range []string{posSessionApproveAction, posSessionManageAction} {
		if s.authz.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    claims.ApproverUserID,
			TenantID:  scope.TenantID,
			CompanyID: scope.CompanyID,
			Action:    action,
			Resource:  posSessionManageResource,
		}).Allowed {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", apperr.Forbidden("approver is not allowed to approve POS session exceptions")
	}
	if err := recordSessionApproval(ctx, claims); err != nil {
		return "", err
	}
	return claims.ApproverUserID, nil
}

// sessionApprovalReferences names a spent session approval for people.
var sessionApprovalReferences = map[string]string{
	approval.ActionOpenSession:       "Open session",
	approval.ActionCloseSession:      "Close session with a cash difference",
	approval.ActionForceCloseSession: "Force close session",
	approvalActionCashOut:            "Cash out over the limit",
}

// recordSessionApproval records a session approval given in person at the
// till, in the operation's transaction, as a decided POS approval request
// (approval.decided fires for workflows). An approval decided from a
// supervisor's device (claims.Requester set) already has its request.
func recordSessionApproval(ctx context.Context, claims approval.Claims) error {
	if claims.Requester != "" || db.TxFromContext(ctx) == nil {
		return nil
	}
	return approvalchain.RecordInPerson(ctx, approvalchain.InPersonApproval{
		Action:         claims.Action,
		ResourceID:     claims.ResourceID,
		Amount:         claims.Amount,
		ApproverUserID: claims.ApproverUserID,
		Reference:      sessionApprovalReferences[claims.Action],
	}, time.Now())
}
