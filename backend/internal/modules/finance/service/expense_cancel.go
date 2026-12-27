package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CancelExpense cancels an expense. A draft, pending or rejected one has
// nothing booked; an approved or paid one has its journals reversed, dated
// today, and one paid out of a till drawer puts the cash back into it (its
// session must still be open). A pending approval request is closed with it.
func (s *DefaultService) CancelExpense(ctx context.Context, req types.CancelExpenseRequest) (map[string]any, error) {
	expenseID := strings.TrimSpace(req.ExpenseID)
	if expenseID == "" {
		return nil, apperr.Validation("expense_id is required")
	}
	reason := strings.TrimSpace(req.Reason)
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	expense, err := loadScopedExpense(ctx, s.Repo(), expenseID, resolved)
	if err != nil {
		return nil, err
	}
	if !s.ownsExpenseOrDecides(ctx, expense) {
		return nil, apperr.NotFoundMsg("expense not found")
	}
	// A booked expense (paid, or approved and waiting to be reimbursed) is
	// cancelled by reversing its journals, so only someone who may record a
	// paid expense (expense:approve) does it.
	status := lowerStatus(expense["status"])
	paid := status == "paid" || status == "approved"
	if paid && (s.authz == nil || s.authz.CheckPermission(ctx, "expense", string(plugincaps.ActionApprove)) != nil) {
		return nil, apperr.Forbidden("cancelling an approved or paid expense needs expense approval permission")
	}
	// Paid out of a till drawer: the cash goes back into that drawer, which
	// is possible only while its session is open (a closed one is counted).
	till := expenseRawPayload(expense)
	tillSession := strings.TrimSpace(crud.Stringify(till["session_id"]))
	if status != "paid" {
		tillSession = ""
	}
	if tillSession != "" {
		sess, err := s.Repo().Get(ctx, "CashierSession", tillSession)
		if err != nil && !apperr.IsNotFound(err) {
			return nil, err
		}
		if sess == nil || lowerStatus(sess["status"]) != "open" {
			return nil, apperr.Validation("this expense was paid out of a till drawer whose session is closed and counted; take the cash back at an open till as a cash-in instead")
		}
	}
	var updated map[string]any
	run := s.withTx
	if paid {
		run = s.withJournalPostingTx
	}
	txErr := run(ctx, func(txCtx context.Context, _ db.Tx) error {
		locked, _, lockErr := s.Repo().ListForUpdate(txCtx, "Expense", map[string]any{"id": expenseID}, 1, 0)
		if lockErr != nil {
			return lockErr
		}
		if len(locked) == 0 {
			return apperr.NotFound("expense", expenseID)
		}
		switch lowerStatus(locked[0]["status"]) {
		case "draft", "pending", "rejected":
		case "approved", "paid":
			// Approved: the accrual (Dr expense / Cr payable) is reversed and
			// nothing was paid out. Paid: the payment journal is reversed too.
			if !paid {
				return apperr.Conflict("the expense was approved or paid meanwhile; reload and try again")
			}
			if err := s.reverseExpenseJournals(txCtx, resolved, expenseID, locked[0], reason); err != nil {
				return err
			}
			if tillSession != "" {
				if _, err := s.posOps.AdjustRegisterCash(audit.OnlyCommitted(txCtx), plugincaps.AdjustRegisterCashOpsRequest{
					RegisterID:     strings.TrimSpace(crud.Stringify(till["register_id"])),
					SessionID:      tillSession,
					Type:           "pay_in",
					Amount:         conv.ToFloat64(locked[0]["amount"]),
					Reason:         "expense cancelled",
					TenantID:       resolved.TenantID,
					CompanyID:      resolved.CompanyID,
					ReferenceType:  "expense",
					ReferenceID:    expenseID,
					Notes:          "Cash back for cancelled " + expenseReference(locked[0]),
					IdempotencyKey: "petty-cash-cancel:" + expenseID,
				}); err != nil {
					return err
				}
			}
		case "cancelled":
			return apperr.Validation("expense is already cancelled")
		default:
			return apperr.Validation("this expense cannot be cancelled")
		}
		patch, said := map[string]any{"status": "cancelled"}, map[string]any(nil)
		if reason != "" {
			raw := maps.Clone(expenseRawPayload(locked[0]))
			if raw == nil {
				raw = map[string]any{}
			}
			raw["cancel_reason"] = reason
			patch["raw_payload"], said = raw, map[string]any{"reason": reason}
		}
		var updErr error
		updated, updErr = s.Repo().Update(txCtx, "Expense", expenseID, patch)
		if updErr != nil {
			return updErr
		}
		if err := s.announce(txCtx, "Expense", expenseID, "", locked[0], said); err != nil {
			return err
		}
		return route.CancelPendingApprovalWorkflow(txCtx, s.Repo(), "expense", expenseID)
	})
	if txErr != nil {
		return nil, txErr
	}
	return map[string]any{"expense": updated, "status": "cancelled"}, nil
}

// expenseRawPayload is an expense row's raw_payload as a map.
func expenseRawPayload(expense map[string]any) map[string]any {
	payload, _ := conv.JSONObject(expense["raw_payload"])
	return payload
}

// reverseExpenseJournals posts a mirror entry, dated today, for every posted
// journal of a paid expense (its booking and, after approval, its payment)
// and marks each original reversed, in the caller's posting transaction.
func (s *DefaultService) reverseExpenseJournals(txCtx context.Context, resolved tenant.ResolvedScope, expenseID string, expense map[string]any, reason string) error {
	refNum := expenseReference(expense)
	// Only the expense's own journals: an id is unique per table, so a journal
	// of another document can carry the same reference_id.
	rows, _, err := s.Repo().List(txCtx, "JournalEntry", map[string]any{"reference_type": "expense", "reference_id": expenseID, "status": "posted"}, 50, 0)
	if err != nil {
		return fmt.Errorf("expense journals: %w", err)
	}
	date := localAccountingDay(time.Now(), s.companyLocation(txCtx, resolved.CompanyID))
	for _, row := range rows {
		journalID := crud.Stringify(row["id"])
		if lowerStatus(row["journal_type"]) == "reversal" {
			continue
		}
		lines, err := s.reversalLinesForJournal(txCtx, resolved.TenantID, resolved.CompanyID, journalID)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			continue
		}
		if _, err := s.postReversal(txCtx, resolved.TenantID, resolved.CompanyID, lines, reversalPosting{
			created: time.Now(), date: date, referenceType: "expense", referenceID: expenseID,
			number: expenseDocumentNumber(expense), key: documentJournalKey("expense_cancel", journalID),
			description: "Reversal for cancelled expense " + refNum, reason: reason, lineNote: "Cancelled expense " + refNum,
		}); err != nil {
			return err
		}
		reversed, err := s.Repo().Update(txCtx, "JournalEntry", journalID, map[string]any{"status": "reversed"})
		if err != nil {
			return fmt.Errorf("mark expense journal reversed: %w", err)
		}
		// The company's rules judge the cancelled expense, not each of its journals.
		if err := crud.PublishStatusChange(rulehooks.Settled(txCtx), "JournalEntry", journalID, row, reversed); err != nil {
			return err
		}
	}
	return nil
}
