package service

import (
	"context"
	"maps"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// openItems seeds a party with three open documents: "old" falls due first,
// then "new", half paid already, then "small".
func openItems(t *testing.T, partyField, invoiceType string) (*DefaultService, *testutil.MockEntityRepository, *stubFinanceRepo, context.Context) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Vendor", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	for _, inv := range []map[string]any{
		{"id": "old", "invoice_number": "INV-1", "due_at": "2026-09-01T00:00:00Z", "total": 114.0, "amount_paid": 0.0, "balance_due": 114.0},
		{"id": "new", "invoice_number": "INV-2", "due_at": "2026-10-01T00:00:00Z", "total": 228.0, "amount_paid": 114.0, "balance_due": 114.0},
		{"id": "small", "invoice_number": "INV-3", "due_at": "2026-11-01T00:00:00Z", "total": 20.0, "amount_paid": 0.0, "balance_due": 20.0},
	} {
		maps.Copy(inv, map[string]any{
			"tenant_id": "t1", "company_id": "c1", "invoice_type": invoiceType, "status": "sent", partyField: "p1", "currency": "EGP",
		})
		mock.Seed("Invoice", inv)
	}
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"cash": "cash", "accounts_receivable": "ar", "accounts_payable": "ap"},
		journalsByKey:  journaledInvoices("old", "new", "small", "note"),
	}
	svc, ctx := newHookTestService(t, mock, finance)
	return svc, mock, finance, ctx
}

func settledAmounts(finance *stubFinanceRepo) map[string]float64 {
	out := map[string]float64{}
	for _, a := range finance.allocations {
		out[a.InvoiceID] += a.Amount
	}
	return out
}

type allocationAnswer struct {
	strategy string
	partial  bool
}

func useAllocationRule(t *testing.T, a *allocationAnswer) *companyRules {
	t.Helper()
	if a == nil {
		return useCompanyRules(t, nil)
	}
	return useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		financePaymentAllocationLogicKey: func(map[string]any) map[string]any {
			return map[string]any{"strategy": a.strategy, "allow_partial": a.partial}
		},
	})
}

// What is left of a credit note after the document it credits goes to the
// party's other documents as the company's rule says, and oldest due first
// without one.
func TestCreditNoteFollowsTheCompanysAllocationRule(t *testing.T) {
	for name, tc := range map[string]struct {
		rule *allocationAnswer
		want map[string]float64
	}{
		"no rule":             {nil, map[string]float64{"new": 114, "old": 20}},
		"newest first":        {&allocationAnswer{allocNewestFirst, true}, map[string]float64{"new": 114, "small": 20}},
		"whole invoices only": {&allocationAnswer{allocOldestDueFirst, false}, map[string]float64{"new": 114, "small": 20}},
		"largest first":       {&allocationAnswer{allocLargestFirst, true}, map[string]float64{"new": 114, "old": 20}},
	} {
		for partyType, doc := range map[string]struct{ field, invoice, note string }{
			"customer": {"customer_id", "sales", "credit_note"},
			"vendor":   {"supplier_id", "purchase", "purchase_credit_note"},
		} {
			svc, mock, finance, ctx := openItems(t, doc.field, doc.invoice)
			mock.Seed("Invoice", map[string]any{"id": "note", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1",
				"invoice_type": doc.note, "status": "sent", doc.field: "p1", "credited_invoice_id": "new",
				"total": 134.0, "balance_due": 134.0, "amount_paid": 0.0})
			rules := useAllocationRule(t, tc.rule)
			note, err := mock.Get(ctx, "Invoice", "note")
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.applyCreditNoteToOpenInvoices(ctx, "t1", "c1", doc.field, "p1", doc.invoice, note, "EGP"); err != nil {
				t.Fatalf("%s, %s: %v", name, partyType, err)
			}
			if got := settledAmounts(finance); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%s, %s: settled %v, want %v", name, partyType, got, tc.want)
			}
			stored, err := mock.Get(ctx, "Invoice", "note")
			if err != nil {
				t.Fatal(err)
			}
			kept, asked := logicinvoke.DecisionsFromPayload(stored["raw_payload"]), rules.asked[financePaymentAllocationLogicKey]
			if tc.rule == nil {
				if len(kept) != 0 || len(asked) != 0 {
					t.Errorf("%s, %s: asked %v, kept %v", name, partyType, asked, kept)
				}
				continue
			}
			want := []map[string]any{{
				"source": "credit_note", "party_type": partyType, "payment_amount": 20.0, "currency": "EGP", "payment_method": "",
				"open_items": 2, "open_total": 134.0,
			}}
			if !reflect.DeepEqual(asked, want) {
				t.Errorf("%s, %s: asked %v, want %v", name, partyType, asked, want)
			}
			if len(kept) != 1 || kept[0].Key != financePaymentAllocationLogicKey || kept[0].Outcome != tc.rule.strategy {
				t.Errorf("%s, %s: the credit note does not name the rule: %v", name, partyType, kept)
			}
		}
	}
}

// A return put on the account settles its sale's invoice, then the others as
// the company's rule says. It leaves no credit, so what settles no other
// invoice in full part-pays them all the same.
func TestReturnCreditFollowsTheCompanysAllocationRule(t *testing.T) {
	for name, tc := range map[string]struct {
		rule   *allocationAnswer
		amount float64
		want   map[string]float64
	}{
		"no rule":             {nil, 130, map[string]float64{"new": 114, "old": 16}},
		"newest first":        {&allocationAnswer{allocNewestFirst, true}, 130, map[string]float64{"new": 114, "small": 16}},
		"whole invoices only": {&allocationAnswer{allocOldestDueFirst, false}, 134, map[string]float64{"new": 114, "small": 20}},
		"none whole":          {&allocationAnswer{allocOldestDueFirst, false}, 130, map[string]float64{"new": 114, "old": 16}},
		"whole, then the rest": {
			&allocationAnswer{allocOldestDueFirst, false}, 144, map[string]float64{"new": 114, "small": 20, "old": 10},
		},
	} {
		svc, _, finance, ctx := openItems(t, "customer_id", "sales")
		rules := useAllocationRule(t, tc.rule)
		ctx, decisions := logicinvoke.WithDecisions(ctx)
		if _, err := svc.CreditReturnToAccount(ctx, "p1", "new", "ret-1", "EGP", tc.amount); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := settledAmounts(finance); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: settled %v, want %v", name, got, tc.want)
		}
		asked := rules.asked[financePaymentAllocationLogicKey]
		if tc.rule == nil {
			if len(asked) != 0 || len(decisions.List()) != 0 {
				t.Errorf("%s: asked %v", name, asked)
			}
			continue
		}
		if len(asked) != 1 || asked[0]["source"] != "return" || asked[0]["party_type"] != "customer" || asked[0]["payment_amount"] != tc.amount-114 {
			t.Errorf("%s: asked %v", name, asked)
		}
		if len(decisions.List()) != 1 {
			t.Errorf("%s: the return is not told which rule decided: %v", name, decisions.List())
		}
	}
}

// A payment in the company's own currency names none; the rule is told it.
func TestPaymentAllocationRuleIsToldTheCurrency(t *testing.T) {
	svc, mock, _, ctx := openItems(t, "customer_id", "sales")
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "status": "completed",
		"customer_id": "p1", "amount": 50.0, "payment_method": "cash",
	})
	rules := useAllocationRule(t, &allocationAnswer{allocOldestDueFirst, true})
	if _, _, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1"); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{
		"source": "payment", "party_type": "customer", "payment_amount": 50.0, "currency": "EGP", "payment_method": "cash",
		"open_items": 3, "open_total": 248.0,
	}}
	if asked := rules.asked[financePaymentAllocationLogicKey]; !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}
