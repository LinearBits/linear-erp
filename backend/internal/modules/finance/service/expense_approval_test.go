package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	types "github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubApprovalRouteExecutor struct {
	result *runner.Result
}

func (s *stubApprovalRouteExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return s.result, nil
}

func (s *stubApprovalRouteExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubApprovalRouteExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

type approvalBudget struct {
	plugincaps.BudgetingPort
	calls []plugincaps.BudgetCheckRequest
}

func (b *approvalBudget) CheckBudget(_ context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	b.calls = append(b.calls, req)
	return plugincaps.BudgetCheckResult{Warnings: []string{"above plan"}}, nil
}

func TestExpenseApprovalFinalization(t *testing.T) {
	runner.Register(&stubApprovalRouteExecutor{result: &runner.Result{Output: map[string]any{"auto_approve": true}}})
	t.Cleanup(func() { runner.Register(nil) })
	for _, status := range []string{"Draft", "pending"} {
		t.Run(status, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			owner := "other"
			if status == "Draft" {
				owner = "u1"
			}
			mock.Seed("Expense", map[string]any{"id": "exp", "tenant_id": "t1", "company_id": "c1", "amount": 50.0, "status": status, "created_by_id": owner})
			finance := accrualFinance()
			svc, ctx := newHookTestService(t, mock, finance)
			budget := &approvalBudget{}
			svc.budgeting = budget
			var out map[string]any
			var err error
			actor := "u1"
			if status == "Draft" {
				actor = expensePolicyApprover
				out, err = svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp"})
			} else {
				out, err = svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp"})
			}
			if err != nil {
				t.Fatal(err)
			}
			warnings, _ := out["budget_warnings"].([]string)
			if len(budget.calls) != 1 || budget.calls[0].Amount != 50 || len(warnings) != 1 || warnings[0] != "above plan" {
				t.Fatalf("budget calls %v and warnings %v", budget.calls, warnings)
			}
			if row := expenseStatus(t, ctx, mock, "exp"); row["approved_by"] != actor || len(finance.journalsByKey) != 1 {
				t.Fatalf("expense %v, journals %v", row, finance.journalsByKey)
			}
		})
	}
}

func TestSubmitExpenseForApproval_AutoApprove(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp-user"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":          true,
				"primary_approver_role": "",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user",
		"id":            "exp-1",
		"tenant_id":     "t1",
		"company_id":    "c1",
		"amount":        50.0,
		"status":        "Draft",
	})

	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-pay"}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), TxMgr: &stubFinanceTxManager{}, Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}()}), finance)
	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{
		ExpenseID: "exp-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "approved" {
		t.Fatalf("expected approved, got %v", out["status"])
	}
	// Approval accrues the expense in the same transaction.
	if j := finance.createdJournal; j == nil || j.ReferenceType != "expense" || j.ReferenceID != "exp-1" || len(finance.createdEntries) != 2 {
		t.Fatalf("expected the expense accrual journal, got %+v", finance.createdJournal)
	}
	if finance.createdEntries[0].AccountID != "acc-exp" || finance.createdEntries[0].Debit != 50 ||
		finance.createdEntries[1].AccountID != "acc-pay" || finance.createdEntries[1].Credit != 50 {
		t.Fatalf("accrual lines: %+v", finance.createdEntries)
	}
	if used, ok := out["used_logic"].(bool); !ok || !used {
		t.Fatalf("expected top-level used_logic true, got %v", out["used_logic"])
	}
}

func TestSubmitExpenseForApproval_PublishesSubmittedEvent(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp-user"})
	rec := testutil.NewEventRecorder()
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":          true,
				"primary_approver_role": "",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user",
		"id":            "exp-2",
		"tenant_id":     "t1",
		"company_id":    "c1",
		"amount":        75.0,
		"status":        "Draft",
	})

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		EventBus: rec.Bus,
		TxMgr:    &stubFinanceTxManager{},
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	}), &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-pay"}})
	_, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{
		ExpenseID: "exp-2",
	})
	if err != nil {
		t.Fatal(err)
	}

	var submitted, approved bool
	for _, evt := range rec.Events() {
		if evt.Type == events.ExpenseSubmitted {
			submitted = true
			if evt.Payload["id"] != "exp-2" || evt.Payload["entity_type"] != "Expense" || evt.Payload["record_change"] != nil {
				t.Fatalf("expense.submitted told %v, want the whole claim without a second change of it", evt.Payload)
			}
		}
		if evt.Type == events.ExpenseApproved {
			approved = true
		}
	}
	if !submitted {
		t.Fatal("expected expense.submitted event")
	}
	if !approved {
		t.Fatal("expected expense.approved event for auto-approved expense")
	}
	if stored, _ := repo.Get(ctx, "Expense", "exp-2"); stored["approved_by"] != "policy:approval.route" {
		t.Fatalf("approved_by = %v, want the policy recorded as the approver", stored["approved_by"])
	}
}

func TestSubmitExpenseForApproval_CreatesWorkflow(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp-user"})
	runner.Register(&stubApprovalRouteExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"auto_approve":            false,
				"primary_approver_role":   "manager",
				"secondary_approver_role": "",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user",
		"id":            "exp-2",
		"tenant_id":     "t1",
		"company_id":    "c1",
		"amount":        500.0,
		"status":        "Draft",
	})

	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}()}), repomock.NoOp{})
	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{
		ExpenseID: "exp-2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "pending" {
		t.Fatalf("expected pending, got %v", out["status"])
	}
	approval, _ := out["approval"].(map[string]any)
	if approval == nil || approval["approval_workflow"] == nil {
		t.Fatal("expected approval workflow")
	}
}

func TestExpenseReferenceAndDate(t *testing.T) {
	pettyCash := map[string]any{"id": "exp-1", "raw_payload": map[string]any{"reference_number": " RCPT-9 "},
		"expense_date": "2026-03-04T10:00:00Z"}
	if got := expenseReference(pettyCash); got != "RCPT-9" {
		t.Fatalf("petty cash reference = %q, want RCPT-9", got)
	}
	if got := expenseReference(map[string]any{"id": "exp-2", "description": " Taxi to bank ", "category": "Travel"}); got != "Taxi to bank" {
		t.Fatalf("claim reference = %q, want what the expense was for", got)
	}
	if got := expenseReference(map[string]any{"id": "exp-3", "category": "Travel"}); got != "Travel" {
		t.Fatalf("claim reference = %q, want the category", got)
	}
	if got := expenseReference(map[string]any{"id": "exp-2"}); got != "exp-2" {
		t.Fatalf("claim reference = %q, want the expense id", got)
	}
	if got := expenseDate(pettyCash).Format("2006-01-02"); got != "2026-03-04" {
		t.Fatalf("expense date = %s, want 2026-03-04", got)
	}
	if got := expenseDate(map[string]any{}); !got.IsZero() {
		t.Fatalf("missing expense date = %v, want zero", got)
	}
}

// amountRouteExecutor approves a claim on its own up to 100 and records the
// amount it was asked about.
type amountRouteExecutor struct{ asked float64 }

func (e *amountRouteExecutor) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	e.asked, _ = input["amount"].(float64)
	return &runner.Result{Output: map[string]any{"auto_approve": e.asked <= 100, "primary_approver_role": "manager"}}, nil
}

func (*amountRouteExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*amountRouteExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// editedBeforeLockRepo applies a waiting edit of the expense amount just
// before the submit takes its row lock.
type editedBeforeLockRepo struct {
	*testutil.MockEntityRepository
	amount float64
}

func (r editedBeforeLockRepo) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if strings.EqualFold(entity, "Expense") {
		if _, err := r.Update(ctx, entity, "exp-race", map[string]any{"amount": r.amount}); err != nil {
			return nil, 0, err
		}
	}
	return r.MockEntityRepository.ListForUpdate(ctx, entity, filters, limit, offset)
}

// A claim edited from 50 to 5000 while its submit is in flight is routed on
// 5000: the tier that approves 50 on its own must not approve it.
func TestSubmitExpenseForApproval_RoutesOnTheAmountUnderTheLock(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp-user"})
	executor := &amountRouteExecutor{}
	runner.Register(executor)
	t.Cleanup(func() { runner.Register(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Expense", map[string]any{
		"created_by_id": "emp-user", "id": "exp-race", "tenant_id": "t1", "company_id": "c1",
		"amount": 50.0, "status": "draft",
	})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-pay"}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(editedBeforeLockRepo{MockEntityRepository: repo, amount: 5000}), TxMgr: &stubFinanceTxManager{},
		Registry: pluginkit.NewServiceRegistry(),
	}), finance)

	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp-race"})
	if err != nil {
		t.Fatal(err)
	}
	if executor.asked != 5000 {
		t.Fatalf("approval routed on %v, want the 5000 the expense holds under the lock", executor.asked)
	}
	if out["status"] != "pending" {
		t.Fatalf("status = %v: a 5000 claim was approved by the tier of the 50 it replaced", out["status"])
	}
}

// A claim the ledger could not book is refused while it is still a draft its
// claimant can correct, not found out at approval once its amount is locked.
func TestSubmitExpenseForApproval_RefusesAnAmountTheLedgerCannotBook(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp-user"})
	for name, amount := range map[string]any{"zero": 0.0, "negative": -5.0, "finer than the currency": 10.555} {
		t.Run(name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Expense", map[string]any{"created_by_id": "emp-user", "id": "exp-bad", "tenant_id": "t1", "company_id": "c1", "amount": amount, "status": "draft"})
			svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), TxMgr: &stubFinanceTxManager{},
				Registry: pluginkit.NewServiceRegistry()}), &stubFinanceRepo{})
			if _, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp-bad"}); !apperr.IsBadRequest(err) {
				t.Fatalf("submit %v: err = %v, want a validation error", amount, err)
			}
			if row, _ := repo.Get(ctx, "Expense", "exp-bad"); row["status"] != "draft" {
				t.Fatalf("expense = %#v, want it still a draft", row)
			}
		})
	}
}

type stubExpenseReceiptPolicyRunner struct{}

func (s *stubExpenseReceiptPolicyRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key == financeExpensePolicyLogicKey {
		return &runner.Result{Output: map[string]any{"allowed": true, "auto_approve": true, "requires_receipt": true}}, nil
	}
	if key == route.ApprovalRouteLogicKey {
		return &runner.Result{Output: map[string]any{"auto_approve": false, "primary_approver_role": "manager"}}, nil
	}
	return &runner.Result{}, nil
}

func (s *stubExpenseReceiptPolicyRunner) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubExpenseReceiptPolicyRunner) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestSubmitExpenseForApproval_RequiresReceiptBlocksAutoApprove(t *testing.T) {
	runner.Register(&stubExpenseReceiptPolicyRunner{})
	t.Cleanup(func() { runner.Register(nil) })

	for _, tc := range []struct {
		name       string
		receiptURL string
		wantStatus string
	}{
		{name: "without receipt", receiptURL: "", wantStatus: "pending"},
		{name: "with receipt", receiptURL: "https://example.com/receipt.pdf", wantStatus: "approved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			exp := map[string]any{
				"id":            "exp-rcpt",
				"tenant_id":     "t1",
				"company_id":    "c1",
				"amount":        40.0,
				"status":        "Draft",
				"created_by_id": "u1",
			}
			if tc.receiptURL != "" {
				exp["receipt_url"] = tc.receiptURL
			}
			mock.Seed("Expense", exp)
			svc, ctx := newHookTestService(t, mock, accrualFinance())
			out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "exp-rcpt"})
			if err != nil {
				t.Fatalf("submit: %v", err)
			}
			if out["status"] != tc.wantStatus {
				t.Fatalf("status = %v, want %v", out["status"], tc.wantStatus)
			}
		})
	}
}
