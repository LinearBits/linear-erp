package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func claimsFixture(t *testing.T, expenses ...map[string]any) (*DefaultService, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	for _, e := range expenses {
		e["tenant_id"], e["company_id"], e["created_by_id"] = "t1", "c1", "emp"
		if e["status"] == nil {
			e["status"] = "draft"
		}
		mock.Seed("Expense", e)
	}
	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-acc", "cash": "cash"}}
	svc, ctx := newHookTestService(t, mock, finance)
	return svc, mock, tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "emp", Role: "employee"})
}

// requestReference is what the approvers of a submitted claim read about it.
func requestReference(submitted map[string]any) any {
	request, _ := submitted["approval"].(map[string]any)["approval_workflow"].(map[string]any)
	raw, _ := request["raw_payload"].(map[string]any)
	return raw["reference"]
}

// receiptOver50 asks for the receipt of an expense of 50 or more, approves
// transport by itself and refuses gifts.
func receiptOver50(in map[string]any) map[string]any {
	out := map[string]any{"allowed": true, "requires_receipt": in["amount"].(float64) >= 50, "auto_approve": in["category"] == "transport", "reason": ""}
	if out["requires_receipt"] == true {
		out["reason"] = "From 50 on we keep the receipt."
	}
	if in["category"] == "gifts" {
		return map[string]any{"allowed": false, "reason": "no gifts"}
	}
	return out
}

// A company's own policy can ask for the receipt: the claim waits for it, and
// the reason reaches the claimant, then the approvers.
func TestSubmitExpense_FollowsTheCompanysPolicy(t *testing.T) {
	link := map[string]any{"receipt_urls": []any{"https://files.example/r.pdf"}, "notes": "kept"}
	svc, mock, ctx := claimsFixture(t,
		map[string]any{"id": "bare", "amount": 60.0, "category": "supplies", "description": "Paper"},
		map[string]any{"id": "with", "amount": 60.0, "category": "supplies", "description": "Paper", "raw_payload": link},
		map[string]any{"id": "taxi", "amount": 10.0, "category": "transport"},
		map[string]any{"id": "long", "amount": 90.0, "category": "transport"},
	)
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{financeExpensePolicyLogicKey: receiptOver50})
	submit := func(id string) (map[string]any, error) {
		return svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: id})
	}
	const asks = "This expense needs its receipt (From 50 on we keep the receipt). Attach it, then try again"
	for _, id := range []string{"bare", "long"} {
		if _, err := submit(id); !refusedByRule(err, financeExpensePolicyLogicKey, asks) {
			t.Errorf("%s: err = %v", id, err)
		}
		if row, _ := mock.Get(ctx, "Expense", id); row["status"] != "draft" {
			t.Errorf("%s: refused, yet %v", id, row["status"])
		}
	}
	want := map[string]any{"category": "supplies", "amount": 60.0, "has_receipt": false, "requester_role": "employee", "currency": "USD"}
	if in := rules.asked[financeExpensePolicyLogicKey][0]; !reflect.DeepEqual(in, want) {
		t.Errorf("asked with %+v, want %+v", in, want)
	}

	out, err := submit("with")
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "pending" || requestReference(out) != "Paper (From 50 on we keep the receipt)" {
		t.Errorf("with its receipt: %+v", out)
	}
	row, _ := mock.Get(ctx, "Expense", "with")
	kept := logicinvoke.DecisionsFromPayload(row["raw_payload"])
	if len(kept) == 0 || kept[0].Key != financeExpensePolicyLogicKey || row["raw_payload"].(map[string]any)["notes"] != "kept" {
		t.Errorf("the claim keeps %+v", row["raw_payload"])
	}
	if out, err := submit("taxi"); err != nil || out["status"] != "approved" {
		t.Errorf("approved by the policy: %+v, %v", out["status"], err)
	}
}

// Under the platform's example a missing receipt only keeps the policy from
// approving a claim by itself.
func TestSubmitExpense_WithoutAPolicyOfTheCompanys(t *testing.T) {
	svc, _, ctx := claimsFixture(t, map[string]any{"id": "bare", "amount": 1200.0, "category": "supplies", "description": "Desk"})
	useCompanyRules(t, nil)
	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "bare"})
	if err != nil || out["status"] != "pending" {
		t.Fatalf("%+v, %v", out, err)
	}
	if requestReference(out) != "Desk" {
		t.Errorf("the approvers read %+v", out["approval"])
	}
}

// A claim in a currency nobody has a rate for is not put to the policy and the
// approvers as if it came to nothing.
func TestSubmitExpense_WithoutAnExchangeRate(t *testing.T) {
	svc, _, ctx := claimsFixture(t, map[string]any{"id": "eur", "amount": 60.0, "currency": "EUR", "category": "transport"})
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{financeExpensePolicyLogicKey: receiptOver50})
	_, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "eur"})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "exchange rate") || len(rules.asked[financeExpensePolicyLogicKey]) != 0 {
		t.Errorf("err = %v, asked %v", err, rules.asked)
	}
}

// Expenses entered as paid, and paid from the drawer, are put to the policy as
// well. A receipt number counts as the receipt, and nobody is asked to approve
// a payout the policy refuses.
func TestPaidExpensesFollowTheCompanysPolicy(t *testing.T) {
	const asks = "This expense needs its receipt (From 50 on we keep the receipt)"
	type entry struct {
		category, reference string
		amount              float64
		receipt             bool
		refusal             string
	}
	entries := []entry{
		{category: "gifts", amount: 5, refusal: "expense does not satisfy company expense policy (no gifts)"},
		{category: "supplies", amount: 60, refusal: asks},
		{category: "supplies", amount: 60, reference: "R-12"},
		{category: "supplies", amount: 60, receipt: true},
		{category: "supplies", amount: 20},
	}
	drawer := &fakeDrawer{}
	svc, _, mock, ctx := pettyCashService(t, drawer)
	record := map[string]func(entry, string) (map[string]any, error){
		"paid": func(e entry, key string) (map[string]any, error) {
			return svc.RecordPaidExpense(ctx, types.RecordPaidExpenseRequest{
				Amount: e.amount, Category: e.category, Description: "Paper", PaymentMethod: "cash",
				ReferenceNumber: e.reference, HasReceipt: e.receipt, IdempotencyKey: key,
			})
		},
		"petty": func(e entry, key string) (map[string]any, error) {
			return svc.RecordPettyCashExpense(ctx, types.RecordPettyCashExpenseRequest{
				SessionID: "sess-1", Amount: e.amount, Category: e.category, Description: "Paper",
				ReferenceNumber: e.reference, HasReceipt: e.receipt, IdempotencyKey: key,
			})
		},
	}
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{financeExpensePolicyLogicKey: receiptOver50})
	for way, do := range record {
		for i, e := range entries {
			out, err := do(e, way+string(rune('a'+i)))
			if e.refusal != "" {
				if !refusedByRule(err, financeExpensePolicyLogicKey, e.refusal) {
					t.Errorf("%s, %+v: err = %v", way, e, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s, %+v: %v", way, e, err)
				continue
			}
			stored, _ := mock.Get(ctx, "Expense", crud.Stringify(out["expense"].(map[string]any)["id"]))
			if kept := logicinvoke.DecisionsFromPayload(stored["raw_payload"]); len(kept) != 1 || kept[0].Key != financeExpensePolicyLogicKey {
				t.Errorf("%s, %+v: the expense does not name the policy: %+v", way, e, stored["raw_payload"])
			}
		}
	}
	paidOut := len(drawer.reqs)

	svc.authz = expenseApprovers{}
	if _, err := record["petty"](entries[0], "asks-nobody"); !refusedByRule(err, financeExpensePolicyLogicKey, "no gifts") {
		t.Errorf("a manager is asked to approve what the policy refuses: %v", err)
	}
	svc.authz = allowAllAuthz{}
	useCompanyRules(t, nil)
	for way, do := range record {
		out, err := do(entries[1], way+"-no-rule")
		if err != nil {
			t.Fatalf("%s without a policy: %v", way, err)
		}
		if raw := out["expense"].(map[string]any)["raw_payload"].(map[string]any); raw[logicinvoke.DecisionsField] != nil {
			t.Errorf("%s without a policy: %+v", way, raw)
		}
	}
	if len(drawer.reqs) != paidOut+1 {
		t.Errorf("the drawer paid out %d more, want 1", len(drawer.reqs)-paidOut)
	}
}

func budgetRule(t *testing.T, more map[string]func(map[string]any) map[string]any) {
	t.Helper()
	answers := map[string]func(map[string]any) map[string]any{
		budgetOverageLogicKey: func(map[string]any) map[string]any { return map[string]any{"action": "require_approval"} },
	}
	for key, answer := range more {
		answers[key] = answer
	}
	useCompanyRules(t, answers)
}

// A claim that nobody has to approve still waits when the budget rule wants an
// approval its claimant may not give: the company administrators are asked,
// and what they decide counts for the budget.
func TestSubmitExpense_BudgetRuleThatWantsAnApproval(t *testing.T) {
	svc, mock, ctx := claimsFixture(t, map[string]any{"id": "taxi", "amount": 10.0, "category": "transport", "description": "Taxi"})
	budgetRule(t, map[string]func(map[string]any) map[string]any{financeExpensePolicyLogicKey: receiptOver50})
	budget := &fakeBudgeting{res: plugincaps.BudgetCheckResult{NeedsApproval: true, Warnings: []string{"Budget \"Travel\" is nearly used"}}}
	svc.budgeting = budget
	out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "taxi"})
	if err != nil {
		t.Fatal(err)
	}
	request, _ := out["approval"].(map[string]any)["approval_workflow"].(map[string]any)
	if out["status"] != "pending" || requestReference(out) != "Taxi" || approvalchain.SnapshotOf(request).ID != budgetApprovers.ID ||
		!reflect.DeepEqual(approvalchain.SnapshotOf(request).RequesterIDs, []string{"emp"}) {
		t.Fatalf("the claim: %+v", out)
	}
	if len(budget.reqs) != 1 || !budget.reqs[0].MayWait || budget.reqs[0].Approved {
		t.Errorf("asked the budget %+v", budget.reqs)
	}
	row, _ := mock.Get(ctx, "Expense", "taxi")
	if row["status"] != "pending" || row["approved_by"] != nil || !reflect.DeepEqual(row["raw_payload"].(map[string]any)[budgetWarningsField], budget.res.Warnings) {
		t.Errorf("the claim is stored as %+v", row)
	}

	budget.res.NeedsApproval = false
	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "boss", Role: "company_admin"})
	if err := svc.applyExpenseChainOutcome(admin, "taxi", approvalchain.StatusApproved, ""); err != nil {
		t.Fatal(err)
	}
	if last := budget.reqs[len(budget.reqs)-1]; !last.Approved || last.MayWait {
		t.Errorf("the administrators' decision does not count for the budget: %+v", last)
	}
	if row, _ := mock.Get(ctx, "Expense", "taxi"); row["status"] != "approved" || row["approved_by"] != "boss" {
		t.Errorf("approved as %+v", row)
	}
}

// A request somebody else's rule or chain opened gives no approval for the
// budget.
func TestExpenseRequest_OnlyTheBudgetsOwnRequestApprovesTheBudget(t *testing.T) {
	svc, _, ctx := claimsFixture(t, map[string]any{"id": "desk", "amount": 40.0, "category": "supplies", "description": "Desk"})
	budgetRule(t, map[string]func(map[string]any) map[string]any{financeExpensePolicyLogicKey: receiptOver50})
	budget := &fakeBudgeting{}
	svc.budgeting = budget
	if out, err := svc.SubmitExpenseForApproval(ctx, types.SubmitExpenseForApprovalRequest{ExpenseID: "desk"}); err != nil || out["status"] != "pending" || len(budget.reqs) != 0 {
		t.Fatalf("%+v, %v, asked %+v", out, err, budget.reqs)
	}
	manager := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "boss", Role: "manager"})
	if err := svc.applyExpenseChainOutcome(manager, "desk", approvalchain.StatusApproved, ""); err != nil {
		t.Fatal(err)
	}
	if len(budget.reqs) != 1 || budget.reqs[0].Approved {
		t.Errorf("asked the budget %+v", budget.reqs)
	}
}

// Whoever approved a payout from the drawer with their PIN approves its budget
// too, when they may.
func TestPettyCash_ItsApproverAnswersForTheBudget(t *testing.T) {
	approval.SetSigningSecret("petty-cash-test-secret-material-32ch")
	t.Cleanup(func() { approval.SetSigningSecret("") })
	for approver, approves := range map[string]bool{"owner": true, "mgr": false} {
		svc, _, _, ctx := pettyCashService(t, &fakeDrawer{})
		svc.authz = budgetAndExpenseApprovers{expenseApprovers{users: map[string]bool{"owner": true, "mgr": true}}}
		budgetRule(t, nil)
		budget := &fakeBudgeting{}
		svc.budgeting = budget
		amount := 20.0
		token, err := approval.Issue(approver, "t1", "c1", approval.Binding{Action: approval.ActionPettyCash, ResourceID: "sess-1", Amount: &amount}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RecordPettyCashExpense(ctx, types.RecordPettyCashExpenseRequest{
			SessionID: "sess-1", Amount: amount, Description: "Milk", IdempotencyKey: "k-1", ApprovalToken: token,
		}); err != nil {
			t.Fatal(err)
		}
		if len(budget.reqs) != 1 || budget.reqs[0].Approved != approves {
			t.Errorf("%s: asked the budget %+v", approver, budget.reqs)
		}
	}
}

// budgetAndExpenseApprovers lets only the owner approve budgets.
type budgetAndExpenseApprovers struct{ expenseApprovers }

func (a budgetAndExpenseApprovers) RoleLimitsForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	if req.Resource == "budget" {
		if req.UserID == "owner" && req.Action == plugincaps.ActionApprove {
			return plugincaps.RoleLimits{}, nil
		}
		return plugincaps.RoleLimits{}, apperr.Forbidden("no")
	}
	return a.expenseApprovers.RoleLimitsForUser(ctx, req)
}

// What the budget said about a bill stays on the bill, for whoever opens it.
func TestBillKeepsItsBudgetWarnings(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-1",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "invoice_date": "2026-09-01", "raw_payload": map[string]any{"note": "kept"}})
	mock.Seed("Invoice", map[string]any{"id": "bill-2", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-2",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "invoice_date": "2026-09-01"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{accountsByType: map[string]string{"accounts_payable": "ap", "general_expense": "pur"}})
	budget := &fakeBudgeting{res: plugincaps.BudgetCheckResult{OverBudget: true, Warnings: []string{"over"}}}
	svc.budgeting = budget
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-1"}); err != nil {
		t.Fatal(err)
	}
	bill, _ := mock.Get(ctx, "Invoice", "bill-1")
	if raw := bill["raw_payload"]; !reflect.DeepEqual(raw, map[string]any{"note": "kept", "budget_warnings": []string{"over"}}) {
		t.Errorf("the bill keeps %+v", raw)
	}
	budget.res = plugincaps.BudgetCheckResult{}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-2"}); err != nil {
		t.Fatal(err)
	}
	if bill, _ = mock.Get(ctx, "Invoice", "bill-2"); bill["raw_payload"] != nil {
		t.Errorf("a bill within its budget keeps %+v", bill["raw_payload"])
	}
}
