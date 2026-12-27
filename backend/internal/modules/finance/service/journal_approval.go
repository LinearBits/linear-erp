package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Manual journal approval: posting a draft that an active journal_entry
// approval chain covers (its amount range holds the journal's total) routes
// it to the chain instead, and the journal waits, pending, in the Approvals
// inbox. The chain's last decision posts it (approved) or returns it to draft
// (rejected). A journal no chain covers posts at once, so the chain's lower
// bound is the company's approval threshold.

const (
	journalStatusPending        = "pending"
	journalWaitsForChainMessage = "This journal is waiting for approval. Its approvers decide it in the Approvals inbox."
)

// registerJournalApprovalOutcome sets how a closed chain request moves its
// journal.
func (s *DefaultService) registerJournalApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordJournalEntry, s.applyJournalChainOutcome)
}

// routeJournalApproval routes a locked draft journal through the approval
// chain covering total, if one does, and marks it pending. It reports whether
// the journal was routed.
func (s *DefaultService) routeJournalApproval(txCtx context.Context, draft map[string]any, total float64) (bool, error) {
	id := crud.Stringify(draft["id"])
	reference := strings.TrimSpace(crud.Stringify(draft["description"]))
	if reference == "" {
		reference = "Manual journal"
	}
	requesters := []string{tenant.FromContext(txCtx).UserID, crud.Stringify(draft["created_by_id"])}
	request, err := approvalchain.Route(txCtx, s.Repo(), approvalchain.RecordJournalEntry, id, reference, total, requesters, time.Now())
	if err != nil || request == nil {
		return false, err
	}
	pending, err := s.Repo().Update(txCtx, "JournalEntry", id, map[string]any{"status": journalStatusPending})
	if err != nil {
		return false, err
	}
	return true, crud.PublishStatusChange(txCtx, "JournalEntry", id, draft, pending)
}

// applyJournalChainOutcome posts (approved) or returns to draft (rejected) the
// journal whose chain request just closed, in the transaction that records
// the decision. The chain's approvers are the authority; the approver is
// recorded as the poster. A period closed while the journal waited still
// refuses the posting.
func (s *DefaultService) applyJournalChainOutcome(ctx context.Context, journalID, decision, _ string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	return s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := s.lockJournal(txCtx, resolved, journalID)
		if err != nil {
			return err
		}
		if st := lowerStatus(row["status"]); st != journalStatusPending {
			return apperr.Conflict("the journal is " + st + ", not waiting for approval")
		}
		switch decision {
		case approvalchain.StatusApproved:
			prepared, err := s.prepareDraftJournal(txCtx, resolved, row)
			if err != nil {
				return err
			}
			if err := s.postPreparedJournal(txCtx, prepared); err != nil {
				return err
			}
		case approvalchain.StatusRejected:
			draft, err := s.Repo().Update(txCtx, "JournalEntry", journalID, map[string]any{"status": "draft"})
			if err != nil {
				return err
			}
			if err := crud.PublishStatusChange(txCtx, "JournalEntry", journalID, row, draft); err != nil {
				return err
			}
		default:
			return apperr.Validation("unknown approval decision " + decision)
		}
		s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
		return nil
	})
}

// refusePendingJournalEdit refuses an edit or delete of a journal waiting for
// its approval chain: the approvers decide what they were shown. The pending
// request is locked, so a decision cannot land between the check and the
// write.
func (s *DefaultService) refusePendingJournalEdit(ctx context.Context, journalID string) error {
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordJournalEntry, journalID)
	if err != nil {
		return err
	}
	if pending != nil {
		return apperr.Conflict(journalWaitsForChainMessage)
	}
	return nil
}
