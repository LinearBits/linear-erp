package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func buildRemoteApprovalDecisionEntry(
	req types.RemoteApproval,
	approver, approverName, decision, onBehalfOf, reason string,
	now time.Time,
) map[string]any {
	decidedAt := now.Format(time.RFC3339)
	entry := map[string]any{
		"approver_user_id": approver,
		"approver_name":    approverName,
		"decision":         decision,
		"decided_at":       decidedAt,
	}
	if onBehalfOf != "" {
		entry[approvalchain.HistoryOnBehalfKey] = onBehalfOf
		req.Payload[approvalchain.HistoryOnBehalfKey] = onBehalfOf
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		entry[approvalchain.HistoryReasonKey] = reason
		req.Payload["decision_reason"] = reason
	}
	req.Payload["decided_by"] = approver
	req.Payload["decided_by_name"] = approverName
	req.Payload["decided_at"] = decidedAt
	return entry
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
