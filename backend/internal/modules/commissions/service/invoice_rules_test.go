package service

import (
	"context"
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func previewOf(t *testing.T, f *fakeCRUD, channel string) map[string]any {
	t.Helper()
	out, err := testService(f).CalculateCommission(scopedCtx("manager"), CalculateCommissionInput{EmployeeID: "u1", SaleTotal: 1000, SalesChannel: channel})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// An invoice is paid for only by a rule that says when it earns, and a rule for
// invoices alone leaves the till's commission as it was.
func TestCommissionRulesByChannel(t *testing.T) {
	till := rule("till", map[string]any{"rate_percent": 5.0, "sales_channel": "pos"})
	invoices := rule("invoices", map[string]any{"rate_percent": 8.0, "sales_channel": "invoice", "earn_on": "paid"})
	both := rule("both", map[string]any{"rate_percent": 3.0, "earn_on": "issued"})
	silent := rule("silent", map[string]any{"rate_percent": 3.0})
	for _, tc := range []struct {
		name, channel string
		rules         []map[string]any
		want          float64
		earnOn        any
	}{
		{"the till rule for a sale", "pos", []map[string]any{till, invoices}, 50, nil},
		{"the invoice rule for an invoice", "invoice", []map[string]any{till, invoices}, 80, "paid"},
		{"one rule for both, at the till", "pos", []map[string]any{both}, 30, nil},
		{"one rule for both, on an invoice", "Invoice", []map[string]any{both}, 30, "issued"},
		{"a rule that says nothing of invoices", "invoice", []map[string]any{till, silent}, 0, nil},
		{"no rule at all", "invoice", nil, 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withLogic(t, logicinvoke.ResolveResult{}, false)
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = tc.rules
			if out := previewOf(t, f, tc.channel); out["commission_amount"] != tc.want || out["earn_on"] != tc.earnOn {
				t.Fatalf("preview = %#v, want %v earned %v", out, tc.want, tc.earnOn)
			}
		})
	}
}

// The company's built-in default still pays a sale when its only rule is for
// invoices, and never pays an invoice.
func TestInvoiceRuleKeepsTheTillDefault(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 20.0, "tier": "standard"}, UsedLogic: true, Source: logicinvoke.SourceEmbed}, true)
	f := newFakeCRUD()
	invoiceOnly := rule("invoices", map[string]any{"rate_percent": 8.0, "sales_channel": "invoice", "earn_on": "paid"})
	before := previewOf(t, f, "pos")["commission_amount"]
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{invoiceOnly}
	if after := previewOf(t, f, "pos")["commission_amount"]; after != before || after == 0.0 {
		t.Fatalf("a till sale pays %v with an invoice rule, %v without", after, before)
	}
	f.rows[commissionstypes.EntityCommissionRule] = nil
	if got := previewOf(t, f, "invoice")["commission_amount"]; got != 0.0 {
		t.Fatalf("the default paid an invoice %v", got)
	}
	// A published table sets the amount; the rule still says whether and when.
	withLogic(t, logicinvoke.ResolveResult{Output: map[string]any{"commission_amount": 7.0}, UsedLogic: true, Source: logicinvoke.SourceCompany}, true)
	if got := previewOf(t, f, "invoice"); got["commission_amount"] != 0.0 {
		t.Fatalf("a published table paid an invoice no rule counts: %#v", got)
	}
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{invoiceOnly}
	if got := previewOf(t, f, "invoice"); got["commission_amount"] != 7.0 || got["earn_on"] != "paid" {
		t.Fatalf("published table on an invoice: %#v", got)
	}
}

// The person the till named as having sold it earns, not the cashier.
func TestSaleCommissionGoesToWhoSoldIt(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	for _, tc := range []struct {
		soldBy any
		want   string
	}{{"u2", "u2"}, {"", "u1"}, {nil, "u1"}} {
		f := newFakeCRUD()
		f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
		payload := map[string]any{"employee_id": "u1", "net_amount": 100.0, "sales_rep_id": tc.soldBy}
		if err := testService(f).onSaleCreated(context.Background(), saleEvent(payload)); err != nil {
			t.Fatal(err)
		}
		if len(f.created) != 1 || f.created[0]["employee_id"] != tc.want || f.created[0]["earned_date"] == "" {
			t.Fatalf("sold by %v: %#v", tc.soldBy, f.created)
		}
	}
}
