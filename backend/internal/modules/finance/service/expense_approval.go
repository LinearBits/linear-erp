package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func loadScopedExpense(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	expenseID string,
	resolved tenant.ResolvedScope,
) (map[string]any, error) {
	expense, err := repo.Get(ctx, "Expense", expenseID)
	if err != nil {
		return nil, fmt.Errorf("get expense: %w", err)
	}
	if expense == nil {
		return nil, apperr.NotFoundMsg("expense not found")
	}
	// Tenant/company isolation: confirm the loaded expense belongs to the caller
	// before mutating its status (the by-id Get does not enforce scope).
	if expTenant := crud.Stringify(expense["tenant_id"]); expTenant != "" && expTenant != resolved.TenantID {
		return nil, apperr.NotFoundMsg("expense not found")
	}
	if resolved.CompanyID != "" {
		if expCompany := crud.Stringify(expense["company_id"]); expCompany != "" && expCompany != resolved.CompanyID {
			return nil, apperr.NotFoundMsg("expense not found")
		}
	}
	return expense, nil
}

// requireExpenseSubmittable allows (re)submission only before approval:
// an approved, paid or cancelled expense must not be reset to pending or
// re-approved (which re-emitted ExpenseApproved).
func requireExpenseSubmittable(status string) error {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "draft", "pending", "rejected":
		return nil
	}
	return apperr.Validation(fmt.Sprintf("expense in status %q cannot be submitted for approval", status))
}

// requireBookableExpenseAmount refuses a claim the ledger could not book, while
// its claimant can still correct it: the amount is locked once it is pending,
// so one found wrong only at approval would wait until someone rejected it.
func (s *DefaultService) requireBookableExpenseAmount(ctx context.Context, resolved tenant.ResolvedScope, expense map[string]any) error {
	if expenseAmount(expense) <= 0 {
		return apperr.Validation("enter an amount greater than zero before submitting the expense").WithDetails(map[string]any{"field": "amount", "reason": "positive"})
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	return requireWholeMinorUnits(expense, decimals, "amount")
}

func expenseAmount(expense map[string]any) float64 {
	return conv.ToFloat64(expense["amount"])
}

// expenseDocumentNumber is the document number an expense's journals carry in
// the ledger's Reference column: the receipt reference recorded with it, else
// none (each ledger line then shows its journal's number, as every other
// posting does; what the expense was for is its description, not a number).
func expenseDocumentNumber(expense map[string]any) string {
	return strings.TrimSpace(crud.Stringify(expenseRawPayload(expense)["reference_number"]))
}

// expenseReference is how an expense's journals name it in their text: the
// receipt reference recorded with it, otherwise what the expense was for (an
// expense has no number; its id would show a raw UUID).
func expenseReference(expense map[string]any) string {
	if ref := expenseDocumentNumber(expense); ref != "" {
		return ref
	}
	for _, key := range []string{"description", "category"} {
		if ref := strings.TrimSpace(crud.Stringify(expense[key])); ref != "" {
			return ref
		}
	}
	return crud.Stringify(expense["id"])
}

// expenseDate reads the expense's supplied date, if any.
func expenseDate(expense map[string]any) time.Time {
	return parseJournalDate(expense["expense_date"])
}

func (s *DefaultService) expenseAccountingDay(ctx context.Context, companyID string, expense map[string]any) time.Time {
	if date := expenseDate(expense); !date.IsZero() {
		return s.accountingDay(ctx, companyID, date, true)
	}
	return localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
}

// expensePolicyApprover is approved_by on an expense the approval policy
// (approval.route) approved without a person: the decision stays attributed.
const expensePolicyApprover = "policy:" + route.ApprovalRouteLogicKey

// SubmitExpenseForApproval routes an expense through approval.route and updates its status.
func (s *DefaultService) SubmitExpenseForApproval(
	ctx context.Context,
	req types.SubmitExpenseForApprovalRequest,
) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.SubmitExpenseForApproval")
	defer span.End()
	ctx = logging.WithOperation(ctx, "finance", "SubmitExpenseForApproval")
	expenseID := req.ExpenseID
	if expenseID == "" {
		return nil, apperr.Validation("expense_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	expense, err := loadScopedExpense(ctx, s.Repo(), expenseID, resolved)
	if err != nil {
		return nil, err
	}
	// Claims are self-service: only the claimant (or someone who decides
	// claims) submits one.
	if !s.ownsExpenseOrDecides(ctx, expense) {
		return nil, apperr.NotFoundMsg("expense not found")
	}
	if err := requireExpenseSubmittable(crud.Stringify(expense["status"])); err != nil {
		return nil, err
	}
	if err := s.requireBookableExpenseAmount(ctx, resolved, expense); err != nil {
		return nil, err
	}

	amount := expenseAmount(expense)

	// Authorization decision: always derive the requester role from the
	// authenticated context, never from the request, otherwise a low-privilege
	// user could self-grant auto-approval.
	requesterRole := resolved.Role
	if requesterRole == "" {
		if scope := tenant.FromContext(ctx); scope.Role != "" {
			requesterRole = scope.Role
		}
	}

	category := crud.Stringify(expense["category"])
	var approval map[string]any
	var updated map[string]any
	var budgetWarnings []string
	var policyOutcome expensePolicyResult
	status := "pending"
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		budgetWarnings = nil
		policyOutcome = expensePolicyResult{}
		// Re-check under a row lock: a concurrent submit/approve between the
		// read above and this write must not reset an approved expense.
		lockedRows, _, lockErr := s.Repo().ListForUpdate(txCtx, "Expense", map[string]any{
			"id": expenseID, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
		}, 1, 0)
		if lockErr != nil {
			return fmt.Errorf("lock expense: %w", lockErr)
		}
		if len(lockedRows) > 0 {
			if err := requireExpenseSubmittable(crud.Stringify(lockedRows[0]["status"])); err != nil {
				return err
			}
			// The approval is routed on the amount, so it is read under the
			// lock: an edit that lands after the read above would otherwise
			// get a large claim approved as the small one it replaced.
			expense = lockedRows[0]
			amount, category = expenseAmount(expense), crud.Stringify(expense["category"])
		}
		decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
		if err != nil {
			return err
		}
		supplierName, err := s.recordedExpenseSupplier(txCtx, resolved, expense, decimals)
		if err != nil {
			return err
		}
		policyAmount := amount
		if converted, convErr := s.approvalAmount(txCtx, resolved.TenantID, resolved.CompanyID,
			crud.Stringify(expense["currency"]), amount, conv.ToFloat64(expense["exchange_rate"]), "expense"); convErr == nil {
			policyAmount = converted
		}
		txCtx, decisions := logicinvoke.WithDecisions(txCtx)
		var policyErr error
		hasReceipt, err := s.expenseHasReceipt(txCtx, resolved.TenantID, resolved.CompanyID, expense)
		if err != nil {
			return err
		}
		policyOutcome, policyErr = evaluateExpensePolicy(txCtx, expense, hasReceipt, policyAmount, category, requesterRole)
		if policyErr != nil {
			return policyErr
		}
		if policyOutcome.autoApprove && (!policyOutcome.requiresReceipt || hasReceipt) {
			approval = map[string]any{"status": "approved", "auto_approved": true}
		} else {
			approval, err = route.SubmitEntityApproval(txCtx, s.Repo(), "expense", expenseID, expenseReference(expense), policyAmount, requesterRole,
				crud.Stringify(expense["created_by_id"]))
			if err != nil {
				return err
			}
		}
		status = "pending"
		if approvalStatus := strings.ToLower(strings.TrimSpace(crud.Stringify(approval["status"]))); approvalStatus == "approved" {
			status = "approved"
		}
		// A resubmitted expense no longer carries the previous rejection. An
		// expense the policy approves records the policy as its approver.
		patch := map[string]any{"status": status, "rejection_reason": nil}
		if status == "approved" {
			patch["approved_by"] = expensePolicyApprover
		}
		if supplierName != "" {
			patch["supplier_name"] = supplierName
		}
		if raw, ok := logicinvoke.PayloadWithDecisions(expense["raw_payload"], decisions.List()); ok {
			patch["raw_payload"] = raw
		}
		updated, err = s.Repo().Update(txCtx, "Expense", expenseID, patch)
		if err != nil {
			return fmt.Errorf("update expense status: %w", err)
		}
		if err := events.PublishDomainEvent(
			txCtx, s.deps.EventBus, s.deps.Outbox, events.ExpenseSubmitted,
			resolved.TenantID, resolved.CompanyID, expenseID, "Expense",
			map[string]any{"status": status, "amount": amount, "category": category},
		); err != nil {
			return err
		}
		if status == "approved" {
			updated, budgetWarnings, err = s.finalizeExpenseApproval(txCtx, resolved, expenseID, expense, updated)
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}

	usedLogic := policyOutcome.usedLogic
	if v, ok := approval["used_logic"].(bool); ok && v {
		usedLogic = true
	}

	out := map[string]any{
		"expense":    updated,
		"approval":   approval,
		"status":     status,
		"used_logic": usedLogic,
	}
	if len(budgetWarnings) > 0 {
		out["budget_warnings"] = budgetWarnings
	}
	return out, nil
}

// accrueApprovedExpense books an approved expense (Dr expense / Cr employee
// payable) in the approval transaction, so an approved expense is always in
// the ledger. As with payroll runs, sales returns and PO receipts, a chart of
// accounts without an expense or payable account fails the approval rather
// than approving an expense the ledger never sees. Idempotent per expense.
func (s *DefaultService) accrueApprovedExpense(txCtx context.Context, tenantID, companyID, expenseID string) error {
	if _, err := s.ProcessExpenseAccounting(txCtx, types.ProcessExpenseAccountingRequest{
		ExpenseID: expenseID, TenantID: tenantID, CompanyID: companyID,
	}); err != nil {
		return fmt.Errorf("post expense accrual: %w", err)
	}
	return nil
}

// ownsExpenseOrDecides reports whether the caller filed the expense or may
// decide expenses (expense:approve).
func (s *DefaultService) ownsExpenseOrDecides(ctx context.Context, expense map[string]any) bool {
	if user := strings.TrimSpace(tenant.FromContext(ctx).UserID); user != "" && crud.Stringify(expense["created_by_id"]) == user {
		return true
	}
	return s.authz != nil && s.authz.CheckPermission(ctx, "expense", string(plugincaps.ActionApprove)) == nil
}
