package service

import (
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A sale's invoice changes only through the sales flows.
func TestSaleInvoice_GenericEditsRefused(t *testing.T) {
	cases := []struct {
		name  string
		patch map[string]any
		ok    bool
	}{
		{"items", map[string]any{"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0}}}, false},
		{"customer", map[string]any{"customer_id": "cust-2"}, false},
		{"date", map[string]any{"invoice_date": "2026-08-01"}, false},
		{"payment amount", map[string]any{"amount_paid": 115.0}, false},
		{"payment status", map[string]any{"payment_status": "unpaid"}, false},
		{"cancel", map[string]any{"status": "cancelled"}, false},
		{"notes", map[string]any{"notes": "delivered"}, true},
		{"form echo", map[string]any{"total": "115.00", "customer_id": "cust-1", "notes": "x"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Invoice", map[string]any{"id": "inv-pos", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
				"total": 115.0, "tax": 15.0, "customer_id": "cust-1", "status": "paid", "sale_id": "sale-1", "invoice_date": "2026-09-01"})
			svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
			_, err := svc.Invoices().Update(ctx, "inv-pos", c.patch)
			if c.ok && err != nil {
				t.Fatalf("err = %v", err)
			}
			if !c.ok && (err == nil || !apperr.IsConflict(err)) {
				t.Fatalf("err = %v, want forbidden", err)
			}
		})
	}
}
