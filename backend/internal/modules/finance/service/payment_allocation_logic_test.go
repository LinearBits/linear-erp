package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// allocationRuleExecutor answers finance.payment_allocation as a rule the company published.
type allocationRuleExecutor struct {
	strategy     string
	allowPartial bool
	inputs       []map[string]any
}

func (e *allocationRuleExecutor) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != financePaymentAllocationLogicKey {
		return &runner.Result{}, nil
	}
	e.inputs = append(e.inputs, input)
	return &runner.Result{
		Output: map[string]any{"strategy": e.strategy, "allow_partial": e.allowPartial},
		Trace:  map[string]any{"source": "company", "revision": 2},
	}, nil
}
func (*allocationRuleExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*allocationRuleExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestSortOpenItemsFollowsTheStrategy(t *testing.T) {
	rows := func() []map[string]any {
		return []map[string]any{
			{"id": "b", "due_at": "2026-03-01", "balance_due": 50.0},
			{"id": "a", "due_at": "2026-01-01", "balance_due": 200.0},
			{"id": "c", "due_at": "2026-02-01", "balance_due": 120.0},
		}
	}
	ids := func(rows []map[string]any) []string {
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, crud.Stringify(r["id"]))
		}
		return out
	}
	for strategy, want := range map[string][]string{
		allocOldestDueFirst: {"a", "c", "b"},
		allocNewestFirst:    {"b", "c", "a"},
		allocLargestFirst:   {"a", "c", "b"},
		allocSmallestFirst:  {"b", "c", "a"},
		"":                  {"a", "c", "b"},
	} {
		r := rows()
		sortOpenItems(r, strategy)
		if got := ids(r); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: order = %v, want %v", strategy, got, want)
		}
	}
	if plan := allocationPlanFromOutput(map[string]any{"strategy": "Newest_First", "allow_partial": false}); plan != (allocationPlan{allocNewestFirst, false}) {
		t.Fatalf("plan = %+v", plan)
	}
	if plan := allocationPlanFromOutput(map[string]any{"strategy": "random"}); plan != defaultAllocationPlan {
		t.Fatalf("unknown strategy gave %+v, want the default", plan)
	}
}

// The company's finance.payment_allocation rule decides which open invoice
// a receipt settles first and whether it may part-pay one; the payment
// records the decision.
func TestAllocatePaymentToOpenInvoices_FollowsTheCompanyRule(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	for _, inv := range []struct {
		id, due string
		total   float64
	}{{"inv-old", "2026-01-10", 300}, {"inv-new", "2026-02-10", 120}} {
		mock.Seed("Invoice", map[string]any{
			"id": inv.id, "tenant_id": "t1", "company_id": "c1", "invoice_number": inv.id,
			"invoice_type": "sales", "status": "sent", "customer_id": "cust-1", "due_at": inv.due,
			"currency": "EGP", "exchange_rate": 1.0, "total": inv.total, "balance_due": inv.total, "amount_paid": 0.0,
		})
	}
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_type": "customer_settlement",
		"status": "completed", "customer_id": "cust-1", "amount": 200.0, "currency": "EGP", "exchange_rate": 1.0,
		"payment_method": "cash",
	})
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev", "exchange_gain_loss": "fx"},
		journalsByKey:  journaledInvoices("inv-old", "inv-new"),
	}
	svc, ctx := newHookTestService(t, mock, finance)
	exec := &allocationRuleExecutor{strategy: allocNewestFirst, allowPartial: false}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	if err != nil {
		t.Fatal(err)
	}
	// Newest first settles the 120 invoice; the 300 one cannot be settled in
	// full and part-payment is off, so 80 stays unapplied.
	if len(settled) != 1 || settled[0].InvoiceID != "inv-new" || settled[0].Amount != 120 || rest != 80 {
		t.Fatalf("settled = %+v rest = %v", settled, rest)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["party_type"] != "customer" || exec.inputs[0]["open_items"] != 2 || exec.inputs[0]["open_total"] != 420.0 {
		t.Fatalf("rule input = %+v", exec.inputs)
	}
	payment, err := mock.Get(ctx, "Payment", "pay-1")
	if err != nil {
		t.Fatal(err)
	}
	want := []logicinvoke.Decision{{Key: financePaymentAllocationLogicKey, Source: "company", Revision: 2, Outcome: allocNewestFirst}}
	if got := logicinvoke.DecisionsFromPayload(payment["raw_payload"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}
}
