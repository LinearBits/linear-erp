package service

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The invoice of a sale on account falls due by the terms its customer agreed
// to, else by the company's own payment terms rule.
func TestSaleInvoice_OnAccountFallsDueByTheTerms(t *testing.T) {
	sold := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	answer := map[string]any{"due_days": 10.0, "payment_terms_label": "Pay within ten days"}
	for _, tc := range []struct {
		what, source string
		customer     map[string]any
		answer       map[string]any
		account      int64
		terms        any
		days         int
	}{
		{"the customer's own terms", "company", map[string]any{"payment_terms": "net_15"}, answer, 40, "net_15", 15},
		{"they need no rule", "", map[string]any{"payment_terms": "net_15"}, nil, 40, "net_15", 15},
		{"the company's rule", "company", map[string]any{"loyalty_tier": "Gold"}, answer, 40, "Pay within ten days", 10},
		{"a rule without words of its own", "company", nil, map[string]any{"due_days": 45.0}, 40, "net_45", 45},
		{"a rule that wants the money at once", "company", nil, map[string]any{"due_days": 0.0, "payment_terms_label": "Due on receipt"}, 40, "immediate", 0},
		{"a rule that answers nothing", "company", nil, map[string]any{}, 40, nil, 0},
		{"the platform's example", "platform", nil, answer, 40, nil, 0},
		{"a sale that is paid", "company", map[string]any{"payment_terms": "net_15"}, answer, 0, nil, 0},
	} {
		t.Run(tc.what, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			customer := map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "status": "active"}
			for field, value := range tc.customer {
				customer[field] = value
			}
			repo.Seed("Customer", customer)
			port := crud.NewCRUDPort(repo)
			svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: salesTestRegistry(port)}), newMockSaleStore(repo))
			var asked *publishedRules
			if tc.source != "" {
				asked = publish(t, tc.source, ruleTable{paymentTermsLogicKey: always(tc.answer)})
			}
			p := saleParams{
				TenantID: "t1", CompanyID: "c1", SaleID: "s1", CustomerID: "cust-1", InvoiceNumber: "INV-1", Currency: "EGP", Now: sold,
				Total: decimal.NewFromInt(100), AmountToAcct: decimal.NewFromInt(tc.account),
			}
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "pos_cashier")
			if err := svc.createSaleInvoice(ctx, port, p); err != nil {
				t.Fatal(err)
			}
			invoices, _, err := port.List(ctx, "Invoice", map[string]any{"sale_id": "s1"}, 10, 0)
			if err != nil || len(invoices) != 1 {
				t.Fatalf("invoices %v, %v", invoices, err)
			}
			got := invoices[0]
			if got["payment_terms"] != tc.terms {
				t.Fatalf("terms %v, want %v", got["payment_terms"], tc.terms)
			}
			if due := conv.ToTime(got["due_at"]); tc.terms == nil && !due.IsZero() || tc.terms != nil && !due.Equal(sold.AddDate(0, 0, tc.days)) {
				t.Fatalf("due %v, want %d days after %v", due, tc.days, sold)
			}
			if tc.what == "the company's rule" {
				in := asked.last(t, paymentTermsLogicKey)
				if in["customer_tier"] != "gold" || in["invoice_total"] != 100.0 || in["currency"] != "EGP" || in["customer_id"] != "cust-1" {
					t.Fatalf("the rule was told %v", in)
				}
			}
		})
	}
}
