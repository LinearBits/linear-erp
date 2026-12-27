package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Remote approvals: a cashier asks for a manager's approval from the POS, a
// manager approves it from another device, and the POS receives a server-minted
// approval token bound exactly like a PIN/badge approval (action, resource,
// amount) and additionally to the requesting user, so only that POS login can
// spend it. The approve and claim steps run under a row lock, so a request is
// decided once and its token is handed out once.

// remoteApprovalActions are the approvals a POS may request remotely. Anything
// else (notably mfa_enrollment) is never remotely approvable.
var remoteApprovalActions = map[string]struct{}{
	approval.ActionVoidSale:             {},
	approval.ActionOpenSession:          {},
	approval.ActionCloseSession:         {},
	approval.ActionForceCloseSession:    {},
	approval.ActionReturnWindowOverride: {},
	approval.ActionProcessReturn:        {},
	approval.ActionResetGiftCardPIN:     {},
	approval.ActionResolveOfflineReturn: {},
	approval.ActionDiscardOfflineSale:   {},
	approval.ActionApplyDiscount:        {},
	approval.ActionCashRefund:           {},
	approval.ActionRefundDeposit:        {},
	approval.ActionPettyCash:            {},
	approval.ActionCashOut:              {},
}

// remoteApprovalDisplayFields are the descriptive metadata keys the POS may set.
// Who asks and for how much are not among them: the server writes those from
// the signed-in requester and the bound amount, so an approver is never shown
// a figure or a name the approval does not carry.
var remoteApprovalDisplayFields = []string{
	"reason", "register_name", "register_id",
}

const (
	remoteApprovalPending   = "pending"
	remoteApprovalApproved  = "approved"
	remoteApprovalRejected  = "rejected"
	remoteApprovalCancelled = "cancelled"
	remoteApprovalExpired   = "expired"
)

// remoteApprovalTTL is how long a request waits for an answer. After it the
// requester is told it expired and approvers can no longer decide it: a stale
// request must not be approved for a sale the cashier has long moved past.
const remoteApprovalTTL = 10 * time.Minute

// remoteApprovalStale reports whether a request was submitted more than
// remoteApprovalTTL before now. A request without a readable submit time is
// not stale.
func remoteApprovalStale(payload map[string]any, now time.Time) bool {
	meta, _ := payload["metadata"].(map[string]any)
	at, err := time.Parse(time.RFC3339, conv.AsString(meta["submitted_at"]))
	if err != nil {
		return false
	}
	return now.Sub(at) > remoteApprovalTTL
}

// RemoteApprovalRequestInput asks for a remote approval of one bound operation.
type RemoteApprovalRequestInput struct {
	ApprovalAction     string   `json:"approval_action"`
	ApprovalResourceID string   `json:"approval_resource_id"`
	ApprovalAmount     *float64 `json:"approval_amount"`
	// ApprovalDiscountPct is how deep a discount cuts: an approver whose own
	// limit is lower is told so when they decide.
	ApprovalDiscountPct *float64       `json:"approval_discount_pct,omitempty"`
	Metadata            map[string]any `json:"metadata"`
}

// RemoteApprovalDecisionInput approves or rejects a pending request. The
// approval_* fields are what the approver was shown; they must still match the
// request, so an approval never covers a request edited after it was listed.
type RemoteApprovalDecisionInput struct {
	ID                 string   `json:"id"`
	Decision           string   `json:"decision"`
	ApprovalAction     string   `json:"approval_action"`
	ApprovalResourceID string   `json:"approval_resource_id"`
	ApprovalAmount     *float64 `json:"approval_amount"`
	// ApproverName is ignored: the decision records the name the server
	// knows the signed-in approver by.
	ApproverName string `json:"approver_name"`
	// Reason is why the approver decided so; a rejection's reason reaches the
	// cashier's notification.
	Reason string `json:"reason,omitempty"`
}

// RemoteApprovalClaimInput polls a request the caller made. Cancel withdraws
// it instead (the cashier closed the dialog): a request nobody has decided, or
// an approval nobody has collected, leaves the approvers' list.
type RemoteApprovalClaimInput struct {
	ID     string `json:"id"`
	Cancel bool   `json:"cancel,omitempty"`
}

func remoteApprovalBinding(payload map[string]any) (action, resourceID string, amount *float64) {
	b, _ := payload["binding"].(map[string]any)
	action = strings.TrimSpace(conv.AsString(b["action"]))
	resourceID = strings.TrimSpace(conv.AsString(b["resource_id"]))
	if raw, ok := b["amount"]; ok && raw != nil {
		if v, ok := conv.AsFloat64(raw); ok {
			amount = &v
		}
	}
	return action, resourceID, amount
}

func validRemoteApprovalAmount(v *float64) bool {
	return v == nil || (!math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= 0)
}

// voidedSaleTotal is the total of the sale a void request is about.
func (s *DefaultService) voidedSaleTotal(ctx context.Context, action, saleID string) (float64, bool) {
	if action != approval.ActionVoidSale || s.deps.CRUD == nil {
		return 0, false
	}
	sale, err := s.deps.CRUD.Get(ctx, "Sale", saleID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.remote_approval.sale_lookup_failed",
				logging.ErrorAttr(err),
				slog.String("sale_id", saleID),
				slog.String(logging.FieldFailureLocation, "pos.service.voidedSaleTotal"),
				slog.String(logging.FieldFailureStep, "get_sale"),
			)
		}
		return 0, false
	}
	if sale == nil {
		return 0, false
	}
	return conv.AsFloat64(sale["total"])
}

// RequestRemoteApproval records a pending remote approval request for the caller.
func (s *DefaultService) RequestRemoteApproval(ctx context.Context, in RemoteApprovalRequestInput) (map[string]any, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	requester := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if requester == "" {
		return nil, apperr.Unauthorized("a signed-in user is required to request an approval")
	}
	action := strings.ToLower(strings.TrimSpace(in.ApprovalAction))
	if !approval.IsManagerApprovalAction(action) {
		return nil, apperr.Validation("approval_action is not remotely approvable")
	}
	if !validRemoteApprovalAmount(in.ApprovalAmount) || !validRemoteApprovalAmount(in.ApprovalDiscountPct) {
		return nil, apperr.Validation("approval_amount must be a non-negative number")
	}
	// Every consumer binds its approval to one resource (sale, register,
	// session, gift card, offline return key); an unbound token fits none.
	resourceID := strings.TrimSpace(in.ApprovalResourceID)
	if resourceID == "" {
		return nil, apperr.Validation("approval_resource_id is required")
	}

	metadata := map[string]any{}
	for _, k := range remoteApprovalDisplayFields {
		if v, ok := in.Metadata[k]; ok {
			metadata[k] = v
		}
	}
	// Which of the company's rules sent the cashier here. The till names it, the
	// server its title, and only one the company has.
	if rule := strings.TrimSpace(conv.AsString(in.Metadata["rule"])); rule != "" {
		if own, err := runner.Own(ctx, rule); err == nil && own {
			metadata["rule"], metadata["rule_title"] = rule, runner.Title(rule)
		}
	}
	now := time.Now().UTC()
	metadata["action"] = action
	metadata["requested_by"] = requester
	metadata["cashier_id"] = requester
	if name := s.userEmployeeName(ctx, requester); name != "" {
		metadata["cashier_name"] = name
	}
	metadata["submitted_at"] = now.Format(time.RFC3339)
	if in.ApprovalDiscountPct != nil && action == approval.ActionApplyDiscount {
		metadata["discount_pct"] = *in.ApprovalDiscountPct
	}
	binding := map[string]any{"action": action, "resource_id": resourceID}
	if in.ApprovalAmount != nil {
		binding["amount"] = *in.ApprovalAmount
		metadata["amount"] = *in.ApprovalAmount
	} else if total, ok := s.voidedSaleTotal(ctx, action, resourceID); ok {
		// A void is bound to its sale alone; the approver still sees what is
		// at stake, read from the sale, never from the till.
		metadata["amount"] = total
	}
	req := types.RemoteApproval{
		ID:              uuid.New().String(),
		Status:          remoteApprovalPending,
		RequesterUserID: requester,
		Payload: map[string]any{
			"workflow_name": "POS Auth: " + action,
			"metadata":      metadata,
			"binding":       binding,
		},
	}
	// The request joins the approvals inbox; approval.requested lets a workflow
	// notify the approvers or escalate, like any other approval request.
	if err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.posRepo.CreateRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, req); err != nil {
			return err
		}
		return approvalchain.PublishRequested(txCtx, remoteApprovalEventRow(req))
	}); err != nil {
		return nil, err
	}
	logging.DomainEvent(ctx, "pos.remote_approval.requested",
		slog.String("approval_id", req.ID),
		slog.String("approval_action", action),
		slog.String("resource_id", resourceID),
	)
	return map[string]any{"id": req.ID, "status": req.Status}, nil
}

// DecideRemoteApproval approves or rejects a pending request. Approving mints
// the bound token for the requester.
func (s *DefaultService) DecideRemoteApproval(ctx context.Context, in RemoteApprovalDecisionInput) (map[string]any, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	decision := strings.ToLower(strings.TrimSpace(in.Decision))
	if decision != "approve" && decision != "reject" {
		return nil, apperr.Validation("decision must be approve or reject")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	approver := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if approver == "" {
		return nil, apperr.Unauthorized("a signed-in user is required to decide an approval")
	}
	// The same approver authority as a session approval (pos:approve or
	// pos:admin), or a stand-in acting for an absent approver who holds it.
	directAllowed := s.canApproveSessions(ctx) || s.canManageSessions(ctx)
	if !directAllowed && tenant.FromContext(ctx).TillRegisterID != "" {
		return nil, apperr.Forbidden("you are not allowed to approve POS requests").
			WithDetails(map[string]any{"reason": "approval_not_allowed"})
	}

	var onBehalfOf string
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		onBehalfOf = ""
		req, err := s.posRepo.LockRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, id)
		if err != nil {
			return err
		}
		if req.Status != remoteApprovalPending {
			return apperr.Conflict("approval request is no longer pending").
				WithDetails(map[string]any{"reason": "approval_already_decided"})
		}
		if remoteApprovalStale(req.Payload, time.Now().UTC()) {
			return apperr.Conflict("this request expired; the cashier can send it again").
				WithDetails(map[string]any{"reason": "approval_expired"})
		}
		if req.RequesterUserID == approver {
			return apperr.Forbidden("you cannot approve your own request").
				WithDetails(map[string]any{"reason": "approval_self"})
		}
		action, resourceID, amount := remoteApprovalBinding(req.Payload)
		if !approval.IsManagerApprovalAction(action) {
			return apperr.Forbidden("approval action is not allowed").
				WithDetails(map[string]any{"reason": "approval_action_not_allowed"})
		}
		now := time.Now().UTC()
		if decision == "reject" {
			if !directAllowed {
				standIn, err := s.remoteApprovalStandIn(txCtx, approver, req, scope, now, false)
				if err != nil {
					return err
				}
				if standIn == "" {
					return apperr.Forbidden("you are not allowed to approve POS requests").
						WithDetails(map[string]any{"reason": "approval_not_allowed"})
				}
				onBehalfOf = standIn
			}
			if action == approval.ActionCashOut && strings.TrimSpace(in.Reason) == "" {
				return apperr.Validation("give a reason for refusing cash out").
					WithDetails(map[string]any{"reason": "cash_out_rejection_reason_required", "field": "reason"})
			}
			approverName := s.accountDisplayName(txCtx, approver)
			entry := map[string]any{
				"approver_user_id": approver,
				"approver_name":    approverName,
				"decision":         decision,
				"decided_at":       now.Format(time.RFC3339),
			}
			if onBehalfOf != "" {
				entry[approvalchain.HistoryOnBehalfKey] = onBehalfOf
				req.Payload[approvalchain.HistoryOnBehalfKey] = onBehalfOf
			}
			if reason := strings.TrimSpace(in.Reason); reason != "" {
				entry[approvalchain.HistoryReasonKey] = reason
				req.Payload["decision_reason"] = reason
			}
			req.Payload["decided_by"] = approver
			req.Payload["decided_by_name"] = approverName
			req.Payload["decided_at"] = now.Format(time.RFC3339)
			req.Status = remoteApprovalRejected
			if err := s.posRepo.UpdateRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, req, entry); err != nil {
				return err
			}
			return approvalchain.PublishDecided(txCtx, remoteApprovalEventRow(req))
		}

		shown := approval.Binding{
			Action:     in.ApprovalAction,
			ResourceID: in.ApprovalResourceID,
			Amount:     in.ApprovalAmount,
		}
		if !remoteApprovalShownMatches(shown, action, resourceID, amount) {
			return apperr.Conflict("approval request changed; reload and review it again").
				WithDetails(map[string]any{"reason": "approval_changed"})
		}
		var reachErr error
		if directAllowed {
			reachErr = s.approverReaches(txCtx, approver, scope, req.Payload, true)
		}
		if !directAllowed || reachErr != nil {
			standIn, err := s.remoteApprovalStandIn(txCtx, approver, req, scope, now, true)
			if err != nil {
				return err
			}
			if standIn == "" {
				if reachErr != nil {
					return reachErr
				}
				return apperr.Forbidden("you are not allowed to approve POS requests").
					WithDetails(map[string]any{"reason": "approval_not_allowed"})
			}
			onBehalfOf = standIn
		}
		approverName := s.accountDisplayName(txCtx, approver)
		entry := map[string]any{
			"approver_user_id": approver,
			"approver_name":    approverName,
			"decision":         decision,
			"decided_at":       now.Format(time.RFC3339),
		}
		if onBehalfOf != "" {
			entry[approvalchain.HistoryOnBehalfKey] = onBehalfOf
			req.Payload[approvalchain.HistoryOnBehalfKey] = onBehalfOf
		}
		if reason := strings.TrimSpace(in.Reason); reason != "" {
			entry[approvalchain.HistoryReasonKey] = reason
			req.Payload["decision_reason"] = reason
		}
		req.Payload["decided_by"] = approver
		req.Payload["decided_by_name"] = approverName
		req.Payload["decided_at"] = now.Format(time.RFC3339)
		token, err := approval.Issue(approver, scope.TenantID, scope.CompanyID, approval.Binding{
			Action:          action,
			ResourceID:      resourceID,
			Amount:          amount,
			RequesterUserID: req.RequesterUserID,
			OnBehalfOf:      onBehalfOf,
		}, now)
		if err != nil {
			return apperr.Internal("could not issue the approval", err)
		}
		req.Status = remoteApprovalApproved
		req.Payload["approval_token"] = token
		if err := s.posRepo.UpdateRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, req, entry); err != nil {
			return err
		}
		return approvalchain.PublishDecided(txCtx, remoteApprovalEventRow(req))
	})
	if txErr != nil {
		return nil, txErr
	}
	status := remoteApprovalRejected
	if decision == "approve" {
		status = remoteApprovalApproved
	}
	logging.DomainEvent(ctx, "pos.remote_approval.decided",
		slog.String("approval_id", id),
		slog.String("status", status),
	)
	return map[string]any{"id": id, "status": status}, nil
}

// remoteApprovalStandIn returns the absent approver user ID that actor may
// stand in for on req, or "" if none qualifies. A till session never acts as a
// stand-in, and nobody may stand in for the requester themselves.
func (s *DefaultService) remoteApprovalStandIn(
	ctx context.Context,
	actor string,
	req types.RemoteApproval,
	scope tenant.ResolvedScope,
	now time.Time,
	checkReach bool,
) (string, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || tenant.FromContext(ctx).TillRegisterID != "" {
		return "", nil
	}
	list, err := approvalchain.StandInsOf(ctx, tx, actor, now)
	if err != nil {
		return "", err
	}
	for _, st := range list {
		if !st.Covers(approvalchain.POSApprovalEntity) || st.ForUserID == "" || st.ForUserID == actor || st.ForUserID == req.RequesterUserID || len(st.Grants) == 0 {
			continue
		}
		allowed := false
		for _, act := range []string{posSessionApproveAction, posSessionManageAction} {
			if s.authz.Authorize(ctx, plugincaps.AuthorizeRequest{
				UserID: st.ForUserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
				Action: act, Resource: posSessionManageResource,
			}).Allowed {
				allowed = true
				break
			}
		}
		if !allowed {
			continue
		}
		if checkReach {
			approverCtx, err := plugincaps.ContextForUser(ctx, s.authz, plugincaps.AuthorizeRequest{
				UserID: st.ForUserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
			})
			if err != nil {
				continue
			}
			if err := s.approverReaches(approverCtx, st.ForUserID, scope, req.Payload, false); err != nil {
				continue
			}
		}
		return st.ForUserID, nil
	}
	return "", nil
}

// remoteApprovalEventRow is the approval request row an approval event
// describes: a POS request is its own record (entity_id = id), its reference
// names what is asked, and its amount is the bound amount. The token never
// rides along.
func remoteApprovalEventRow(req types.RemoteApproval) map[string]any {
	action, resourceID, amount := remoteApprovalBinding(req.Payload)
	meta, _ := req.Payload["metadata"].(map[string]any)
	reference := approval.ActionName(action)
	if register := strings.TrimSpace(conv.AsString(meta["register_name"])); register != "" {
		reference += " · " + register
	}
	// Who is waiting: the inbox row and a workflow notification name the cashier.
	if cashier := strings.TrimSpace(conv.AsString(meta["cashier_name"])); cashier != "" {
		reference += " · " + cashier
	}
	raw := map[string]any{"reference": reference, "action": action, "resource_id": resourceID}
	if amount != nil {
		raw["amount"] = *amount
	} else if shown, ok := conv.AsFloat64(meta["amount"]); ok {
		raw["amount"] = shown
	}
	row := map[string]any{
		"id":          req.ID,
		"entity_type": "POSApproval",
		"entity_id":   req.ID,
		"status":      req.Status,
		"raw_payload": raw,
		// Who is told a request waits: a supervisor or above decides till
		// requests (pos approve).
		"required_approvers": []any{approvalchain.RoleSupervisor},
	}
	if reason := strings.TrimSpace(conv.AsString(req.Payload["decision_reason"])); reason != "" {
		row[approvalchain.HistoryField] = []map[string]any{{approvalchain.HistoryReasonKey: reason}}
	}
	return row
}

func remoteApprovalShownMatches(shown approval.Binding, action, resourceID string, amount *float64) bool {
	if !strings.EqualFold(strings.TrimSpace(shown.Action), action) ||
		strings.TrimSpace(shown.ResourceID) != resourceID {
		return false
	}
	if (shown.Amount == nil) != (amount == nil) {
		return false
	}
	return amount == nil || math.Abs(*shown.Amount-*amount) < 0.005
}

// closeRemoteApproval stores a request that ended without a decision (withdrawn
// or expired) and says so: the approvers' notifications stop waiting.
func (s *DefaultService) closeRemoteApproval(ctx context.Context, scope tenant.ResolvedScope, req types.RemoteApproval, at string) error {
	if err := s.posRepo.UpdateRemoteApproval(ctx, scope.TenantID, scope.CompanyID, req,
		map[string]any{"decision": req.Status, "decided_at": at}); err != nil {
		return err
	}
	return approvalchain.PublishDecided(ctx, remoteApprovalEventRow(req))
}

// ClaimRemoteApproval reports a request's status to the user who made it and,
// once approved, hands over its approval token exactly once. With Cancel the
// requester withdraws the request; one already decided and collected is
// reported as it is.
func (s *DefaultService) ClaimRemoteApproval(ctx context.Context, in RemoteApprovalClaimInput) (map[string]any, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)

	var out map[string]any
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		req, err := s.posRepo.LockRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, id)
		if err != nil {
			return err
		}
		if caller == "" || req.RequesterUserID != caller {
			return apperr.Forbidden("only the requester can collect this approval")
		}
		_, uncollected := req.Payload["approval_token"]
		if in.Cancel && (req.Status == remoteApprovalPending || (req.Status == remoteApprovalApproved && uncollected)) {
			now := time.Now().UTC().Format(time.RFC3339)
			req.Status = remoteApprovalCancelled
			delete(req.Payload, "approval_token")
			req.Payload["cancelled_at"] = now
			out = map[string]any{"id": id, "status": remoteApprovalCancelled}
			return s.closeRemoteApproval(txCtx, scope, req, now)
		}
		if req.Status == remoteApprovalPending && remoteApprovalStale(req.Payload, time.Now().UTC()) {
			now := time.Now().UTC().Format(time.RFC3339)
			req.Status = remoteApprovalExpired
			req.Payload["expired_at"] = now
			out = map[string]any{"id": id, "status": remoteApprovalExpired}
			return s.closeRemoteApproval(txCtx, scope, req, now)
		}
		out = map[string]any{
			"id":               id,
			"status":           req.Status,
			"approved_by":      conv.AsString(req.Payload["decided_by"]),
			"approved_by_name": conv.AsString(req.Payload["decided_by_name"]),
		}
		// The manager writes a refusal's reason for the cashier to read.
		if reason := strings.TrimSpace(conv.AsString(req.Payload["decision_reason"])); reason != "" {
			out["decision_reason"] = reason
		}
		if req.Status != remoteApprovalApproved {
			return nil
		}
		token := strings.TrimSpace(conv.AsString(req.Payload["approval_token"]))
		if token == "" {
			if _, claimed := req.Payload["claimed_at"]; claimed {
				return apperr.Conflict("approval was already collected")
			}
			return apperr.Conflict("approval has no token; ask the manager to approve it again")
		}
		out["approval_token"] = token
		delete(req.Payload, "approval_token")
		req.Payload["claimed_at"] = time.Now().UTC().Format(time.RFC3339)
		return s.posRepo.UpdateRemoteApproval(txCtx, scope.TenantID, scope.CompanyID, req, nil)
	})
	if txErr != nil {
		return nil, txErr
	}
	return out, nil
}
