package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// lockedRequest reads the request under a row lock that lasts until the
// update's transaction ends. Of two decisions made at the same moment the
// second therefore reads what the first decided and is refused, whichever
// caller the update came through; the lock is also the one a cancellation of
// the request's record takes before it touches the run, so the two cannot
// wait on each other.
func (a approvalRequests) lockedRequest(ctx context.Context, id string) (map[string]any, error) {
	lock := map[string]any{"id": id, "__skip_total": true}
	if _, _, err := a.repo.ListForUpdate(ctx, approvalWorkflowEntity, lock, 1, 0); err != nil {
		return nil, fmt.Errorf("lock approval request: %w", err)
	}
	return a.repo.Get(ctx, approvalWorkflowEntity, id)
}

// afterUpdate delivers the decision that just closed the request to the
// process run waiting for it, records on the request what became of the run,
// and moves the request's record (approved, sent back with the reason, or
// sent back because the request was cancelled) when its module registered
// how. It runs in the transaction of the update: the run and the record move
// if and only if the decision commits, and a delivery or outcome that fails
// fails the decision instead of losing it.
func (a approvalRequests) afterUpdate(ctx context.Context, id string, data map[string]any) error {
	if _, closed := approvalDecided[conv.AsString(data["status"])]; !closed {
		return a.announceNextStage(ctx, id, data)
	}
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if err := approvalchain.PublishDecided(ctx, row); err != nil {
		return err
	}
	return a.closeRecord(ctx, row, conv.AsString(data["status"]))
}

// closeRecord moves what waited for a request that was just closed with
// status: the process run of a rule request (answered, or cancelled with the
// request), and the record, through the outcome its module registered. A
// cancelled request sends its record back too (approvalchain.ApplyOutcome):
// nobody will decide it, so nothing may keep waiting for it.
func (a approvalRequests) closeRecord(ctx context.Context, row map[string]any, status string) error {
	if !approvalchain.IsChainRequest(row) {
		delivery, err := route.DeliverApprovalDecision(ctx, row, route.ClosingDecisionOf(row))
		if err != nil {
			return err
		}
		if delivery != nil {
			if _, err := a.repo.Update(ctx, approvalWorkflowEntity, conv.AsString(row["id"]), map[string]any{"raw_payload": delivery.RawPayload(row)}); err != nil {
				return fmt.Errorf("record process delivery on approval request: %w", err)
			}
		}
		if !approvalchain.HasOutcome(conv.AsString(row["entity_type"])) {
			return nil
		}
	}
	return approvalchain.ApplyOutcome(ctx, row, status)
}

// announceNextStage publishes approval.requested for a chain request a
// decision just moved to its next stage, so that stage's approvers are told it
// waits for them, as the first stage's were when it was submitted. Only a
// decision that moves the stage writes current_level (decideChainStage; a
// client's current_level is dropped first); one that leaves the stage
// waiting for more approvals announces nothing.
func (a approvalRequests) announceNextStage(ctx context.Context, id string, data map[string]any) error {
	if _, advanced := data[approvalStageField]; !advanced {
		return nil
	}
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if !approvalchain.IsChainRequest(row) {
		return nil
	}
	return approvalchain.PublishRequested(ctx, row)
}

// beforeDelete closes what waits for a pending request about to be deleted
// as if the request were cancelled: the process run is cancelled and the
// record sent back (a workflow run parked at a "Request approval" step
// fails), because with the request gone nothing could ever answer them.
func (a approvalRequests) beforeDelete(ctx context.Context, id string) error {
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if !isPendingApproval(conv.AsString(row["status"])) {
		return nil
	}
	// Deleting a pending request withdraws it, so it takes what cancelling it
	// takes: the requester or a company administrator.
	if !mayCancelApproval(row, tenant.FromContext(ctx)) {
		return apperr.Forbidden("only the requester or a company administrator can withdraw this request")
	}
	if !approvalchain.IsChainRequest(row) {
		_, err = route.DeliverApprovalDecision(ctx, row, route.ApprovalDecision{Status: route.ApprovalCancelled})
		if err != nil || !approvalchain.HasOutcome(conv.AsString(row["entity_type"])) {
			return err
		}
	}
	return approvalchain.ApplyOutcome(ctx, row, approvalchain.StatusCancelled)
}
