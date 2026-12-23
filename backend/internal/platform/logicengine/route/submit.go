package route

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SubmitEntityApproval routes an entity for approval and creates the
// ApprovalWorkflow request its approvers decide. An active approval chain
// covering the entity routes it through the chain's stages. Otherwise
// approval.route routes it, and the request is linked to the rule's process
// run when that run stopped to wait for the decision: deciding the request
// resumes the run (DeliverApprovalDecision); the company administrators are
// always among its approvers. Either way requesterIDs and the caller may not
// decide the request (unless nobody else can: CanSelfApprove), and the decision that closes it moves
// the entity on the server (approvalchain.ApplyOutcome). reference is the
// entity's number, shown with the request.
func SubmitEntityApproval(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	entityType, entityID, reference string,
	amount float64,
	requesterRole string,
	requesterIDs ...string,
) (map[string]any, error) {
	// Submissions of one record take turns: two made at the same moment would
	// otherwise both find no pending request and each open one.
	if err := approvalchain.LockRecord(ctx, entityType, entityID); err != nil {
		return nil, err
	}
	// A request left pending by an earlier submission is locked, as deciding
	// it locks it: a decision made at this moment either lands first, and the
	// request is no longer pending here, or waits for this submission.
	existing, err := pendingApprovalWorkflow(ctx, repo.ListForUpdate, entityType, entityID)
	if err != nil {
		return nil, err
	}
	requesters, err := approvalchain.WithKeyOwners(ctx, compactRequesterIDs(append([]string{tenant.FromContext(ctx).UserID}, requesterIDs...)))
	if err != nil {
		return nil, err
	}
	if existing != nil {
		// An approval chain outranks the approval.route rule. While a chain
		// covers the record, a resubmission keeps the request its approvers
		// were already asked to decide: the rule is not consulted, so it can
		// neither approve the record past the chain nor void the request.
		chain, err := approvalchain.Match(ctx, repo, entityType, amount)
		if err != nil {
			return nil, err
		}
		if chain != nil {
			out := map[string]any{
				"status":            "pending",
				"approval_workflow": existing,
				"existing_workflow": true,
				"approver_chain":    existing["required_approvers"],
				"used_logic":        false,
			}
			if snap := approvalchain.SnapshotOf(existing); snap != nil {
				out["approval_chain"] = snap.Name
			}
			addProcessRunID(out, ApprovalProcessOf(existing))
			return out, nil
		}
	}
	if existing == nil {
		chained, err := approvalchain.Route(ctx, repo, entityType, entityID, reference, amount, requesters, time.Now())
		if err != nil {
			return nil, err
		}
		if chained != nil {
			out := map[string]any{
				"status":            "pending",
				"approval_workflow": chained,
				"approver_chain":    chained["required_approvers"],
				"used_logic":        false,
			}
			if snap := approvalchain.SnapshotOf(chained); snap != nil {
				out["approval_chain"] = snap.Name
			}
			return out, nil
		}
	}
	approvalRoute := EvaluateApprovalRoute(ctx, entityType, entityID, amount, requesterRole)
	// Whoever the rule names, the company's administrators can decide too: a
	// request never waits for a role nobody holds.
	approvalRoute.ApproverChain = approvalchain.WithAdminApprover(approvalRoute.ApproverChain)
	out := map[string]any{
		"auto_approve":            approvalRoute.AutoApprove,
		"primary_approver_role":   approvalRoute.PrimaryApproverRole,
		"secondary_approver_role": approvalRoute.SecondaryApproverRole,
		"approver_chain":          approvalRoute.ApproverChain,
		"used_logic":              approvalRoute.UsedLogic,
	}
	if approvalRoute.AutoApprove {
		// Nobody is asked: a run that stopped to wait has no request to wait
		// for, and a request left pending by an earlier submission is void.
		if err := approvalRoute.Process.Release(ctx); err != nil {
			return nil, err
		}
		if existing != nil {
			if err := cancelLockedApprovalWorkflow(ctx, repo, existing); err != nil {
				return nil, err
			}
		}
		out["status"] = "approved"
		return out, nil
	}
	if existing != nil {
		// The pending request keeps the run it was created with.
		if err := approvalRoute.Process.Release(ctx); err != nil {
			return nil, err
		}
		out["status"] = "pending"
		out["approval_workflow"] = existing
		out["existing_workflow"] = true
		addProcessRunID(out, ApprovalProcessOf(existing))
		return out, nil
	}

	approversJSON, err := json.Marshal(approvalRoute.ApproverChain)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	rawPayload := map[string]any{
		"used_logic": approvalRoute.UsedLogic,
		"amount":     amount,
	}
	if len(requesters) > 0 {
		rawPayload[approvalRequesters] = requesters
	}
	if reference = strings.TrimSpace(reference); reference != "" {
		rawPayload["reference"] = reference
	}
	approvalRoute.Process.AddTo(rawPayload)
	record := map[string]any{
		"id":                 uuid.New().String(),
		"tenant_id":          scope.TenantID,
		"company_id":         scope.CompanyID,
		"entity_type":        entityType,
		"entity_id":          entityID,
		"status":             "pending",
		"current_level":      1,
		"required_approvers": json.RawMessage(approversJSON),
		"approvals":          json.RawMessage("[]"),
		"raw_payload":        rawPayload,
	}
	created, err := approvalchain.CreateRequest(ctx, repo, record)
	if err != nil {
		return nil, err
	}
	if err := approvalchain.PublishRequested(ctx, created); err != nil {
		return nil, err
	}
	out["status"] = "pending"
	out["approval_workflow"] = created
	addProcessRunID(out, approvalRoute.Process)
	return out, nil
}

// compactRequesterIDs drops blank and repeated ids.
func compactRequesterIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// addProcessRunID reports the process run that waits for the request's decision.
func addProcessRunID(out map[string]any, waiting *ApprovalProcess) {
	if waiting != nil {
		out["process_run_id"] = waiting.RunID
	}
}

// CancelPendingApprovalWorkflow closes the entity's pending approval request,
// when it has one, because nobody will decide it any more (the record was
// withdrawn), and cancels the process run that waited for the decision. It
// must run inside the transaction that withdraws the record.
//
// The request is found under a row lock, the lock a decision through the
// entity API takes before it touches the run: a decision made at the same
// moment either lands first and stands (the request is no longer pending and
// is left alone) or waits for the cancellation and is then refused.
func CancelPendingApprovalWorkflow(ctx context.Context, repo plugincaps.CRUDPort, entityType, entityID string) error {
	pending, err := pendingApprovalWorkflow(ctx, repo.ListForUpdate, entityType, entityID)
	if err != nil || pending == nil {
		return err
	}
	return cancelLockedApprovalWorkflow(ctx, repo, pending)
}

// cancelLockedApprovalWorkflow closes a pending request whose row the caller
// has locked: it cancels the run that waits for the decision, then records
// the cancellation, who made it and what became of the run on the request,
// and publishes approval.decided.
func cancelLockedApprovalWorkflow(ctx context.Context, repo plugincaps.CRUDPort, approval map[string]any) error {
	scope := tenant.FromContext(ctx)
	decision := ApprovalDecision{Status: ApprovalCancelled, DecidedBy: scope.UserID, DecidedByRole: scope.Role}
	delivery, err := DeliverApprovalDecision(ctx, approval, decision)
	if err != nil {
		return err
	}
	history, err := ApprovalHistoryWith(approval, decision, time.Now())
	if err != nil {
		return err
	}
	patch := map[string]any{"status": ApprovalCancelled, ApprovalHistoryField: history}
	if delivery != nil {
		patch["raw_payload"] = delivery.RawPayload(approval)
	}
	updated, err := repo.Update(ctx, "ApprovalWorkflow", conv.AsString(approval["id"]), patch)
	if err != nil {
		return fmt.Errorf("cancel approval request: %w", err)
	}
	return approvalchain.PublishDecided(ctx, updated)
}

// LockedPendingApprovalWorkflow returns the entity's pending ApprovalWorkflow
// under a row lock that lasts until the transaction ends, or nil when none is
// pending: a decision made at the same moment waits for the caller. Outside a
// transaction the lock is released with the statement.
func LockedPendingApprovalWorkflow(ctx context.Context, repo plugincaps.CRUDPort, entityType, entityID string) (map[string]any, error) {
	return pendingApprovalWorkflow(ctx, repo.ListForUpdate, entityType, entityID)
}

// PendingApprovalWorkflow is LockedPendingApprovalWorkflow without the lock:
// a preview read that never blocks a decision being made at the same moment.
func PendingApprovalWorkflow(ctx context.Context, repo plugincaps.CRUDPort, entityType, entityID string) (map[string]any, error) {
	return pendingApprovalWorkflow(ctx, repo.List, entityType, entityID)
}

// maxEntityApprovalWorkflows bounds how many approval requests of one entity
// LatestApprovalWorkflow reads; an entity is resubmitted a handful of times.
const maxEntityApprovalWorkflows = 200

// LatestApprovalWorkflow returns the entity's most recently created
// ApprovalWorkflow in the caller's scope, whatever its status, or nil when
// the entity was never routed for approval.
func LatestApprovalWorkflow(ctx context.Context, repo plugincaps.CRUDPort, entityType, entityID string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{
		"entity_type":  entityType,
		"entity_id":    entityID,
		"__skip_total": true,
	}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	rows, err := repo.ListData(ctx, "ApprovalWorkflow", filters, maxEntityApprovalWorkflows, 0)
	if err != nil {
		return nil, err
	}
	var latest map[string]any
	var latestAt time.Time
	for _, row := range rows {
		at := conv.ToTime(row["created_at"])
		if latest == nil || at.After(latestAt) {
			latest, latestAt = row, at
		}
	}
	return latest, nil
}

// listApprovalWorkflows is the read pendingApprovalWorkflow goes through:
// CRUDPort.ListForUpdate, which keeps the row locked until the transaction ends.
type listApprovalWorkflows func(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)

func pendingApprovalWorkflow(
	ctx context.Context,
	list listApprovalWorkflows,
	entityType, entityID string,
) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{
		"entity_type": entityType,
		"entity_id":   entityID,
		"status":      "pending",
	}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}

	res := pagination.Resolve(1, 1)
	rows, _, err := list(ctx, "ApprovalWorkflow", filters, res.Size, res.Offset)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}
