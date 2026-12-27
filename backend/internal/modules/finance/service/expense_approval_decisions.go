package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// expenseOwner identifies whose expense it is, for the self-approval checks:
// paid_by is the employee the expense is reimbursed to, created_by_id the user
// who filed it.
func expenseOwner(expense map[string]any) map[string]any {
	return map[string]any{"employee_id": expense["paid_by"], "created_by_id": expense["created_by_id"]}
}

func (s *DefaultService) expenseReviewers() entityplugin.Reviewers {
	return entityplugin.Reviewers{Authz: s.authz, Resource: "expense", Action: plugincaps.ActionApprove}
}

// expenseDecisionStatuses are the statuses an expense awaits a decision in.
var expenseDecisionStatuses = map[string]bool{"pending": true}

// beginExpenseDecision loads the expense for approve/reject: scoped to the
// caller, still awaiting a decision, not the caller's own, and not held by a
// pending approval request (that request's named approvers decide it in the
// Approvals inbox, which records the decision before applying it here).
func (s *DefaultService) beginExpenseDecision(ctx context.Context, expenseID, verb string) (tenant.ResolvedScope, map[string]any, error) {
	expenseID = strings.TrimSpace(expenseID)
	if expenseID == "" {
		return tenant.ResolvedScope{}, nil, apperr.Validation("expense_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return tenant.ResolvedScope{}, nil, err
	}
	expense, err := loadScopedExpense(ctx, s.Repo(), expenseID, resolved)
	if err != nil {
		return tenant.ResolvedScope{}, nil, err
	}
	if !expenseDecisionStatuses[strings.ToLower(strings.TrimSpace(crud.Stringify(expense["status"])))] {
		return tenant.ResolvedScope{}, nil, apperr.Validation("only pending expenses can be " + verb + "d")
	}
	if err := entityplugin.RejectSelfApproval(ctx, s.expenseReviewers(), expenseOwner(expense), "expense"); err != nil {
		if verb == "reject" && apperr.IsForbidden(err) {
			return tenant.ResolvedScope{}, nil, apperr.Forbidden("you cannot reject your own expense")
		}
		return tenant.ResolvedScope{}, nil, err
	}
	pending, err := route.LockedPendingApprovalWorkflow(ctx, s.Repo(), "expense", expenseID)
	if err != nil {
		return tenant.ResolvedScope{}, nil, fmt.Errorf("find pending approval request: %w", err)
	}
	if pending != nil {
		return tenant.ResolvedScope{}, nil, apperr.Conflict("this expense has a pending approval request; " + verb + " it from the Approvals inbox")
	}
	// The inbox records a rejection on the request before applying it here; if
	// applying it failed, the expense is still pending behind a rejected
	// request and must not be approved around it.
	if verb == "approve" {
		latest, err := route.LatestApprovalWorkflow(ctx, s.Repo(), "expense", expenseID)
		if err != nil {
			return tenant.ResolvedScope{}, nil, fmt.Errorf("find latest approval request: %w", err)
		}
		if latest != nil && strings.EqualFold(strings.TrimSpace(crud.Stringify(latest["status"])), "rejected") {
			return tenant.ResolvedScope{}, nil, apperr.Conflict("the approval request for this expense was rejected; resubmit it for approval")
		}
	}
	return resolved, expense, nil
}

// lockPendingExpense row-locks the expense and re-checks it still awaits a
// decision, so concurrent approve/reject calls decide it once. The locked row
// is returned: its amount is what gets budget-checked and booked.
func (s *DefaultService) lockPendingExpense(txCtx context.Context, resolved tenant.ResolvedScope, expenseID, verb string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(txCtx, "Expense", map[string]any{
		"id": expenseID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock expense: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFoundMsg("expense not found")
	}
	if !expenseDecisionStatuses[strings.ToLower(strings.TrimSpace(crud.Stringify(rows[0]["status"])))] {
		return nil, apperr.Conflict("the expense was already decided; it can no longer be " + verb + "d")
	}
	return rows[0], nil
}

// ApproveExpense approves a pending expense and accrues it (Dr expense / Cr
// employee payable) in the same transaction, with the expense row locked.
func (s *DefaultService) ApproveExpense(ctx context.Context, req types.ApproveExpenseRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ApproveExpense")
	defer span.End()
	ctx = logging.WithOperation(ctx, "finance", "ApproveExpense")

	resolved, expense, err := s.beginExpenseDecision(ctx, req.ExpenseID, "approve")
	if err != nil {
		return nil, err
	}
	expenseID := crud.Stringify(expense["id"])
	if expenseID == "" {
		expenseID = strings.TrimSpace(req.ExpenseID)
	}

	var updated map[string]any
	var budgetWarnings []string
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		updated, budgetWarnings, err = s.approveLockedExpense(txCtx, resolved, expenseID, false)
		return err
	})
	if txErr != nil {
		return nil, txErr
	}

	out := map[string]any{
		"expense": updated,
		"status":  "approved",
	}
	if len(budgetWarnings) > 0 {
		out["budget_warnings"] = budgetWarnings
	}
	return out, nil
}

// RejectExpense rejects a pending expense with the reviewer's reason. Nothing
// was booked for it, so nothing is reversed.
func (s *DefaultService) RejectExpense(ctx context.Context, req types.RejectExpenseRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.RejectExpense")
	defer span.End()
	ctx = logging.WithOperation(ctx, "finance", "RejectExpense")

	_, reason, err := entityplugin.RejectionRequest{ID: req.ExpenseID, Reason: req.Reason}.Parse()
	if err != nil {
		return nil, err
	}
	resolved, expense, err := s.beginExpenseDecision(ctx, req.ExpenseID, "reject")
	if err != nil {
		return nil, err
	}
	expenseID := crud.Stringify(expense["id"])
	if expenseID == "" {
		expenseID = strings.TrimSpace(req.ExpenseID)
	}

	var updated map[string]any
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var err error
		updated, err = s.rejectLockedExpense(txCtx, resolved, expenseID, reason)
		return err
	})
	if txErr != nil {
		return nil, txErr
	}
	return map[string]any{"expense": updated, "status": "rejected"}, nil
}

// approveLockedExpense approves a pending expense inside the caller's
// transaction: the row is locked, the budget checked, the expense accrued
// (Dr expense / Cr employee payable) and the approval published.
func (s *DefaultService) approveLockedExpense(txCtx context.Context, resolved tenant.ResolvedScope, expenseID string, inInbox bool) (map[string]any, []string, error) {
	locked, err := s.lockPendingExpense(txCtx, resolved, expenseID, "approve")
	if err != nil {
		return nil, nil, err
	}
	// Whoever approves (directly, or as the last stage of the request in the
	// Approvals inbox) is not the one the expense is reimbursed to or who filed it.
	// The inbox itself lets whoever filed it decide only when none of its approvers
	// is left to, which it alone knows.
	filedIt := inInbox && tenant.FromContext(txCtx).UserID != "" && tenant.FromContext(txCtx).UserID == crud.Stringify(locked["created_by_id"])
	if !filedIt {
		if err := entityplugin.RejectSelfApproval(txCtx, s.expenseReviewers(), expenseOwner(locked), "expense"); err != nil {
			return nil, nil, err
		}
	}
	txCtx, decisions := logicinvoke.WithDecisions(txCtx)
	check := s.expenseBudgetRequest(txCtx, resolved.TenantID, resolved.CompanyID, expenseID, locked)
	if inInbox && ownRule(txCtx, budgetOverageLogicKey) {
		if check.Approved, err = s.decidesBudgetRequest(txCtx, expenseID); err != nil {
			return nil, nil, err
		}
	}
	warnings, err := s.checkBudget(txCtx, check)
	if err != nil {
		return nil, nil, err
	}
	if raw, ok := payloadAfterChecks(locked["raw_payload"], decisions.List(), warnings); ok {
		if _, err := s.Repo().Update(txCtx, "Expense", expenseID, map[string]any{"raw_payload": raw}); err != nil {
			return nil, nil, err
		}
	}
	updated, err := s.finalizeExpenseApproval(txCtx, resolved, expenseID, locked, nil)
	return updated, warnings, err
}

// decidesBudgetRequest reports whether the request being decided in the
// Approvals inbox is the one the budget rule asked for (routeExpense). Whoever
// decides it gives that approval, also standing in for an absent administrator.
func (s *DefaultService) decidesBudgetRequest(ctx context.Context, expenseID string) (bool, error) {
	request, err := route.LatestApprovalWorkflow(ctx, s.Repo(), approvalchain.RecordExpense, expenseID)
	if err != nil {
		return false, fmt.Errorf("find the approval request: %w", err)
	}
	if request == nil {
		return false, nil
	}
	chain := approvalchain.SnapshotOf(request)
	return chain != nil && chain.ID == budgetApprovers.ID, nil
}

// finalizeExpenseApproval books an approved expense whose budget was checked.
// Policy approval already changed the row (submitted) and emitted
// ExpenseSubmitted; a human decision still needs to record the approver.
func (s *DefaultService) finalizeExpenseApproval(txCtx context.Context, resolved tenant.ResolvedScope, expenseID string, locked, submitted map[string]any) (map[string]any, error) {
	amount, updated := expenseAmount(locked), submitted
	if submitted == nil {
		var err error
		updated, err = s.Repo().Update(txCtx, "Expense", expenseID, map[string]any{
			"status": "approved", "approved_by": tenant.FromContext(txCtx).UserID,
		})
		if err != nil {
			return nil, err
		}
	}
	if err := s.accrueApprovedExpense(txCtx, resolved.TenantID, resolved.CompanyID, expenseID); err != nil {
		return nil, err
	}
	if err := events.PublishDomainEvent(
		txCtx, s.deps.EventBus, s.deps.Outbox, events.ExpenseApproved,
		resolved.TenantID, resolved.CompanyID, expenseID, "Expense",
		map[string]any{"status": "approved", "amount": amount},
	); err != nil {
		return nil, err
	}
	return updated, nil
}

// rejectLockedExpense rejects a pending expense with the reviewer's reason
// inside the caller's transaction. Nothing was booked for it, so nothing is
// reversed.
func (s *DefaultService) rejectLockedExpense(txCtx context.Context, resolved tenant.ResolvedScope, expenseID, reason string) (map[string]any, error) {
	locked, err := s.lockPendingExpense(txCtx, resolved, expenseID, "reject")
	if err != nil {
		return nil, err
	}
	updated, err := s.Repo().Update(txCtx, "Expense", expenseID, map[string]any{
		"status": "rejected", "rejection_reason": reason,
	})
	if err != nil {
		return nil, err
	}
	if err := events.PublishDomainEvent(
		txCtx, s.deps.EventBus, s.deps.Outbox, events.ExpenseRejected,
		resolved.TenantID, resolved.CompanyID, expenseID, "Expense",
		map[string]any{"reason": reason, "amount": expenseAmount(locked)},
	); err != nil {
		return nil, err
	}
	return updated, nil
}

// applyExpenseChainOutcome moves an expense whose approval chain request just
// closed: approved and accrued after the chain's last stage, or rejected with
// the approver's reason. It runs in the transaction that records the
// decision; the chain's approvers are the authority.
func (s *DefaultService) applyExpenseChainOutcome(ctx context.Context, expenseID, decision, reason string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	if decision == approvalchain.StatusApproved {
		_, _, err = s.approveLockedExpense(ctx, resolved, expenseID, true)
		return err
	}
	if reason == "" {
		reason = "rejected in the approval chain"
	}
	_, err = s.rejectLockedExpense(ctx, resolved, expenseID, reason)
	return err
}
