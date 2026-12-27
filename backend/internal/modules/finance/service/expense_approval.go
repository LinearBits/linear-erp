package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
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

// What approved_by says of an expense that was approved without a person, so
// the decision stays attributed: by the approval policy (approval.route), or by
// the company's rule on expenses.
const (
	expensePolicyApprover = "policy:" + route.ApprovalRouteLogicKey
	expenseRuleApprover   = "policy:" + financeExpensePolicyLogicKey
)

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
	category := crud.Stringify(expense["category"])
	var updated map[string]any
	var routed expenseRoute
	status := "pending"
	txErr := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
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
		txCtx, decisions := logicinvoke.WithDecisions(txCtx)
		routed, err = s.routeExpense(txCtx, resolved, expenseID, expense)
		if err != nil {
			return err
		}
		status = "pending"
		if approvalStatus := strings.ToLower(strings.TrimSpace(crud.Stringify(routed.approval["status"]))); approvalStatus == "approved" {
			status = "approved"
		}
		// A resubmitted expense no longer carries the previous rejection. An
		// expense a rule approves records the rule as its approver.
		patch := map[string]any{"status": status, "rejection_reason": nil}
		if status == "approved" {
			patch["approved_by"] = routed.approver
		}
		if supplierName != "" {
			patch["supplier_name"] = supplierName
		}
		if raw, ok := payloadAfterChecks(expense["raw_payload"], decisions.List(), routed.budgetWarnings); ok {
			patch["raw_payload"] = raw
		}
		updated, err = s.Repo().Update(txCtx, "Expense", expenseID, patch)
		if err != nil {
			return fmt.Errorf("update expense status: %w", err)
		}
		submitted := map[string]any{"status": status, "amount": amount, "category": category}
		if status != "approved" {
			return s.announce(txCtx, "Expense", expenseID, events.ExpenseSubmitted, expense, submitted)
		}
		// Approved at once: the change of the record is its approval.
		whole := entitypolicy.WithoutSecretFields(updated)
		if whole == nil {
			whole = make(map[string]any, len(submitted))
		}
		maps.Copy(whole, submitted)
		if err := events.PublishDomainEvent(
			txCtx, s.deps.EventBus, s.deps.Outbox, events.ExpenseSubmitted,
			resolved.TenantID, resolved.CompanyID, expenseID, "Expense", whole,
		); err != nil {
			return err
		}
		updated, err = s.finalizeExpenseApproval(txCtx, resolved, expenseID, expense, updated)
		return err
	})
	if txErr != nil {
		return nil, txErr
	}

	usedLogic := routed.policy.usedLogic
	if v, ok := routed.approval["used_logic"].(bool); ok && v {
		usedLogic = true
	}

	out := map[string]any{
		"expense":    updated,
		"approval":   routed.approval,
		"status":     status,
		"used_logic": usedLogic,
	}
	if len(routed.budgetWarnings) > 0 {
		out["budget_warnings"] = routed.budgetWarnings
	}
	return out, nil
}

// expenseRoute is where a submitted expense goes: what its policy says, and who
// approves it, or that nobody has to and which rule says so (approver).
type expenseRoute struct {
	policy         expensePolicyResult
	approval       map[string]any
	approver       string
	budgetWarnings []string
}

// routeExpense asks the company's expense policy about a submitted expense and,
// unless that approves it, its approval chain or rule. One that nobody has to
// approve is then held against its budget. Where the budget rule wants an
// approval its claimant may not give, the company administrators are asked for
// it and the expense waits for them.
func (s *DefaultService) routeExpense(ctx context.Context, resolved tenant.ResolvedScope, expenseID string, expense map[string]any) (expenseRoute, error) {
	var out expenseRoute
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return out, err
	}
	amount, err := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID,
		crud.Stringify(expense["currency"]), expenseAmount(expense), conv.ToFloat64(expense["exchange_rate"]), "The expense")
	if err != nil {
		return out, err
	}
	hasReceipt, err := s.expenseHasReceipt(ctx, resolved.TenantID, resolved.CompanyID, expense)
	if err != nil {
		return out, err
	}
	role := requesterRole(ctx, resolved)
	out.policy, err = evaluateExpensePolicy(ctx, base, hasReceipt, amount, crud.Stringify(expense["category"]), role)
	if err != nil {
		return out, err
	}
	if err := out.policy.requireReceipt(ctx, hasReceipt); err != nil {
		return out, err
	}
	reference, claimant := expenseReference(expense)+out.policy.because(), crud.Stringify(expense["created_by_id"])
	if out.policy.autoApprove && (!out.policy.requiresReceipt || hasReceipt) {
		out.approval, out.approver = map[string]any{"status": "approved", "auto_approved": true}, expenseRuleApprover
	} else {
		out.approver = expensePolicyApprover
		out.approval, err = route.SubmitEntityApproval(ctx, s.Repo(), "expense", expenseID, reference, amount, role, claimant)
		if err != nil || !strings.EqualFold(crud.Stringify(out.approval["status"]), "approved") {
			return out, err
		}
	}
	check := s.expenseBudgetRequest(ctx, resolved.TenantID, resolved.CompanyID, expenseID, expense)
	check.MayWait = true
	budget, err := s.askBudget(ctx, check)
	if err != nil {
		return out, err
	}
	out.budgetWarnings = budget.Warnings
	if !budget.NeedsApproval {
		return out, nil
	}
	request, err := approvalchain.Open(ctx, s.Repo(), budgetApprovers, approvalchain.RecordExpense, expenseID, reference, amount,
		[]string{tenant.FromContext(ctx).UserID, claimant}, time.Now())
	if err != nil {
		return out, err
	}
	out.approval = map[string]any{
		"status": "pending", "approval_workflow": request, "approver_chain": request["required_approvers"], "used_logic": true,
	}
	return out, nil
}

// budgetApprovers sends an expense that the company's budget rule wants
// approved to those who may approve budgets.
var budgetApprovers = approvalchain.Chain{
	ID: "rule:" + budgetOverageLogicKey, Name: "Budget rule", RecordType: approvalchain.RecordExpense, Active: true,
	Stages: []approvalchain.Stage{{
		Name: "Budget", Approver: approvalchain.Approver{Type: approvalchain.ApproverRole, Role: approvalchain.RoleCompanyAdmin}, RequiredApprovals: 1,
	}},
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
