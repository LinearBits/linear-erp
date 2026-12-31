package credentials

import (
	"context"
	"log/slog"
	"strings"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approval/reach"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) VerifyEmployeePIN(
	ctx context.Context,
	req types.VerifyEmployeePINRequest,
) (types.AuthActionResponse, error) {
	// scope.CompanyID is the SESSION's company when one is already set on ctx
	// (ResolveScope prefers ctx over the request body and errors on a
	// mismatch); req.CompanyID is client-supplied JSON and must never be used
	// directly for the company-access check below: an empty
	// req.CompanyID must not be able to bypass a session that IS company
	// scoped just by omitting the field.
	scope, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return types.AuthActionResponse{}, err
	}

	if req.PIN == "" {
		return types.AuthActionResponse{}, apperr.Validation("pin is required")
	}

	// Throttle failed checks per calling session before the lookup so employee
	// ids cannot be probed without limit; unknown employees and wrong PINs
	// return the same error.
	callerLimit := posCallerLimit(scope.UserID)
	if err := s.checkCredentialFailureLimits(ctx, posCredAttemptWindow, callerLimit); err != nil {
		return types.AuthActionResponse{}, err
	}

	var employee map[string]any

	// 1. Resolve Employee record
	if req.EmployeeID != "" {
		employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"id": req.EmployeeID})
	}
	if err == nil && employee == nil && req.UserID != "" {
		// Try finding by direct ID or linked user_id
		employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"id": req.UserID})
		if err == nil && employee == nil {
			employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"user_id": req.UserID})
		}
	}

	if err != nil {
		return types.AuthActionResponse{}, err
	}
	if employee == nil {
		s.recordCredentialFailure(ctx, posCredAttemptWindow, callerLimit)
		return types.AuthActionResponse{}, apperr.Forbidden("invalid pin")
	}

	// 2. Check PIN against the stored row: an employee lookup never carries
	// the credential hash.
	empID := strings.TrimSpace(conv.AsString(employee["id"]))
	stored, err := s.crud.Get(ctx, "Employee", empID)
	if err != nil && !apperr.IsNotFound(err) {
		return types.AuthActionResponse{}, err
	}
	targetLimit := posPINLimit(empID, stored)
	if err := s.checkCredentialFailureLimits(ctx, posCredAttemptWindow, targetLimit); err != nil {
		return types.AuthActionResponse{}, err
	}
	if !employeePINMatches(stored, req.PIN) {
		s.recordCredentialFailure(ctx, posCredAttemptWindow, targetLimit, callerLimit)
		return types.AuthActionResponse{}, apperr.Forbidden("invalid pin")
	}

	// 3. Verify Access & Role — use the resolved session company, not the raw
	// request field.
	res, err := s.verifyEmployeeAccess(ctx, employee, scope.CompanyID, req.RegisterID)
	if err != nil {
		return types.AuthActionResponse{}, err
	}

	// 4. When this verification backs an approval (void/refund/override), the verified
	// employee must actually hold approver authority — do not trust the client filter.
	if strings.TrimSpace(req.ApproverRoleFilter) != "" {
		uid := strings.TrimSpace(conv.AsString(employee["user_id"]))
		if uid == "" {
			return types.AuthActionResponse{}, apperr.Forbidden("insufficient_role: approver has no linked account")
		}
		if err := s.validateApproverAuthority(ctx, uid, req.RegisterID, req.ApproverRoleFilter); err != nil {
			return types.AuthActionResponse{}, err
		}
	}

	// Resolve the verified employee's OWN effective permissions so the POS
	// terminal can evaluate cashier-scoped permission checks against the
	// PIN/badge-authenticated cashier rather than the browser session's
	// identity.
	effectivePermissions := s.resolveEmployeeEffectivePermissions(ctx, employee, scope.TenantID, scope.CompanyID)
	approverUserID := strings.TrimSpace(conv.AsString(employee["user_id"]))

	s.recordPOSLogin(ctx, employee)
	data := map[string]any{
		"verified":              true,
		"employee":              employeeResponse(ctx, employee),
		"user":                  res["user"],
		"effective_permissions": effectivePermissions,
	}
	if strings.TrimSpace(req.ApproverRoleFilter) != "" {
		if err := s.attachApprovalToken(ctx, data, approverUserID, scope.TenantID, scope.CompanyID, req.ApprovalTarget); err != nil {
			return types.AuthActionResponse{}, err
		}
	}
	return types.AuthActionResponse{Success: true, Data: data}, nil
}

// resolveEmployeeEffectivePermissions computes the PIN/badge-verified employee's
// OWN effective permissions as a resource→action→granted map, resolved strictly
// from the employee's own role — never the calling user's ctx scope. This is the
// backend half of closing the shared-terminal identity gap: the caller of
// verifyEmployeePIN/Badge is an admin/manager tenant session, so trusting ctx
// role here would leak the caller's permissions to the cashier. Returns an empty
// (fail-closed) map when no role can be resolved.
func (s *Service) resolveEmployeeEffectivePermissions(ctx context.Context, employee map[string]any, tenantID, companyID string) map[string]map[string]bool {
	userID := strings.TrimSpace(conv.AsString(employee["user_id"]))
	posRole := strings.TrimSpace(conv.AsString(employee["pos_role"]))

	// Linked employee: reuse the authorization capability so custom-role grants
	// are included. Sanitize the scope to only the tenant and the till's
	// company so the port's "no active UserRole" fallback resolves to an empty
	// role (fail-closed) instead of the calling user's role carried in the
	// original ctx. The company stays: without one the repository lists only
	// tenant-wide assignments, and a cashier's is a company one.
	if userID != "" {
		authPort := pluginkit.AuthorizationFromRegistry(s.registry)
		permCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
		if perms, err := authPort.GetPermissions(permCtx, userID, tenantID); err == nil && len(perms) > 0 {
			return plugincaps.PermissionSliceToMap(perms)
		}
		// Fail closed for linked accounts: never fall back to standalone pos_role
		// when permissions are empty or the authorization lookup fails.
		return map[string]map[string]bool{}
	}

	// Standalone employee (pos_role only, no linked account): resolve from the
	// static role registry. No roleID means no custom grants, which is correct
	// for pos_role-only cashiers.
	if posRole != "" {
		return platformauth.ListEffectivePermissions(ctx, posRole, "", posRole)
	}

	return map[string]map[string]bool{}
}

// recordPOSLogin updates last_pos_login_at on the employee record.
func (s *Service) recordPOSLogin(ctx context.Context, employee map[string]any) {
	if employee == nil {
		return
	}
	empID := conv.AsString(employee["id"])
	if strings.TrimSpace(empID) == "" {
		return
	}
	if _, err := s.crud.Update(ctx, "Employee", empID, map[string]any{
		"last_pos_login_at": time.Now(),
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.record_pos_login.update_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.service.recordPOSLogin"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("employee_id", logging.EventID(empID)),
			slog.String("module", "auth"),
		)
	}
}

func employeePINMatches(employee map[string]any, pin string) bool {
	hash := strings.TrimSpace(conv.AsString(employee["pos_pin_hash"]))
	return hash != "" && pin != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) == nil
}

// attachApprovalToken adds a server-minted approval token for an approver whose
// credential and approver authority were just verified. Void/return/session
// paths require this token; a bare approver id from the client is not
// accepted. The token authorizes only the target the client asked for, and an
// approver whose own limit does not reach that far is told so here.
func (s *Service) attachApprovalToken(ctx context.Context, data map[string]any, approverUserID, tenantID, companyID string, target types.ApprovalTarget) error {
	// A request naming no action gets no token. Any non-empty action must be in
	// the explicit manager/POS approval allowlist so manager credentials can
	// never mint login MFA tokens, gift-card redemption tokens, or arbitrary actions.
	action := strings.ToLower(strings.TrimSpace(target.ApprovalAction))
	if action == "" {
		return nil
	}
	if !approval.IsManagerApprovalAction(action) {
		return apperr.BadRequest("unsupported approval action")
	}
	problem, err := reach.Problem(ctx, pluginkit.AuthorizationFromRegistry(s.registry), s.crud,
		reach.Approver{UserID: approverUserID, TenantID: tenantID, CompanyID: companyID},
		reach.Step{Action: target.ApprovalAction, Amount: target.ApprovalAmount, DiscountPercent: target.ApprovalDiscountPct})
	if err != nil {
		return err
	}
	if problem != "" {
		return apperr.Forbidden(problem).WithDetails(map[string]any{"reason": "approver_limit_exceeded"})
	}
	token, err := approval.Issue(approverUserID, tenantID, companyID, approval.Binding{
		Action:     target.ApprovalAction,
		ResourceID: target.ApprovalResourceID,
		Amount:     target.ApprovalAmount,
	}, time.Now())
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "auth.approval_token.issue_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "auth.service.attachApprovalToken"),
		)
		return nil
	}
	data["approval_token"] = token
	return nil
}
