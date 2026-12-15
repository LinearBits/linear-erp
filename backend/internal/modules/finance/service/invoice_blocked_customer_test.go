package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A blocked or archived customer cannot be sent a new sales invoice; a till
// sale's invoice and a bill are not this check's business.
func TestIssuingASalesInvoiceRefusesABlockedCustomer(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	for id, row := range map[string]map[string]any{
		"cust-ok":       {"status": "active"},
		"cust-blocked":  {"status": "Blocked"},
		"cust-archived": {"status": "active", "archived": true},
	} {
		row["id"], row["tenant_id"], row["company_id"], row["full_name"] = id, "tenant-1", "company-1", id
		if _, err := repo.Create(ctx, "Customer", row); err != nil {
			t.Fatal(err)
		}
	}
	invoice := func(customerID string) map[string]any {
		return map[string]any{"invoice_type": "sales", "customer_id": customerID, "total": 10.0}
	}
	if err := svc.refuseBlockedInvoiceCustomer(ctx, invoice("cust-ok"), invoicekind.Sales); err != nil {
		t.Fatalf("active customer: %v", err)
	}
	for _, id := range []string{"cust-blocked", "cust-archived"} {
		if err := svc.refuseBlockedInvoiceCustomer(ctx, invoice(id), invoicekind.Sales); !apperr.IsBadRequest(err) {
			t.Fatalf("%s: err %v, want refused", id, err)
		}
	}
	tillSale := invoice("cust-blocked")
	tillSale["sale_id"] = "sale-1"
	if invoiceIsPOSSale(tillSale) {
		if err := svc.refuseBlockedInvoiceCustomer(ctx, tillSale, invoicekind.Sales); err != nil {
			t.Fatalf("a till sale's invoice: %v", err)
		}
	}
	if err := svc.refuseBlockedInvoiceCustomer(ctx, invoice("cust-blocked"), invoicekind.Purchase); err != nil {
		t.Fatalf("a bill: %v", err)
	}
}
