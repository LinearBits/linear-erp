package service

import (
	"context"
	"strings"
	"testing"
	"time"
)

// An invoice in a currency the company has not allowed (Settings → Finance)
// is refused; the base currency and allowed ones are taken.
func TestInvoiceCurrencyMustBeAllowed(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	line := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "c1", "currency": "JPY", "items": line}); err == nil ||
		!strings.Contains(err.Error(), "document currencies") {
		t.Fatalf("JPY with default settings: err = %v", err)
	}
	for _, code := range []string{"USD", "eur"} {
		if _, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "c1", "currency": code, "items": line}); err != nil {
			t.Fatalf("%s: %v", code, err)
		}
	}
	svc2, ctx2 := newInvoicePricingService(t)
	setCompanySettings(t, svc2, ctx2, map[string]any{"document_currencies": []any{}})
	if _, err := svc2.Invoices().Create(ctx2, map[string]any{"customer_id": "c1", "currency": "EUR", "items": line}); err == nil {
		t.Fatal("EUR must be refused when the company allows no foreign currency")
	}
}

// A supplier bill issued without a due date or terms takes its supplier's
// terms, else the company's default bill terms; sales invoices are untouched.
func TestBillPaymentTermsDefaults(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	bill := map[string]any{"invoice_type": "purchase", "supplier_id": "missing", "invoice_date": "2026-03-01"}
	if err := svc.fillBillPaymentTerms(ctx, bill); err != nil {
		t.Fatal(err)
	}
	if bill["payment_terms"] != "net_30" {
		t.Fatalf("unset: terms = %v, want net_30", bill["payment_terms"])
	}

	setCompanySettings(t, svc, ctx, map[string]any{"default_bill_terms": "net_60"})
	bill = map[string]any{"invoice_type": "purchase", "supplier_id": "missing", "invoice_date": "2026-03-01"}
	if err := svc.fillBillPaymentTerms(ctx, bill); err != nil {
		t.Fatal(err)
	}
	if err := setInvoiceDates(bill, now); err != nil {
		t.Fatal(err)
	}
	if due := bill["due_at"].(time.Time); due.Format(time.DateOnly) != "2026-04-30" {
		t.Fatalf("company net_60: due %v", due)
	}

	if _, err := svc.Repo().Create(ctx, "Vendor", map[string]any{"id": "v1", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "Net 15"}); err != nil {
		t.Fatal(err)
	}
	bill = map[string]any{"invoice_type": "purchase", "supplier_id": "v1"}
	if err := svc.fillBillPaymentTerms(ctx, bill); err != nil {
		t.Fatal(err)
	}
	if bill["payment_terms"] != "Net 15" {
		t.Fatalf("supplier terms = %v", bill["payment_terms"])
	}

	given := map[string]any{"invoice_type": "purchase", "supplier_id": "v1", "payment_terms": "immediate"}
	if err := svc.fillBillPaymentTerms(ctx, given); err != nil {
		t.Fatal(err)
	}
	sale := map[string]any{"invoice_type": "sales", "customer_id": "c1"}
	if err := svc.fillBillPaymentTerms(ctx, sale); err != nil {
		t.Fatal(err)
	}
	if given["payment_terms"] != "immediate" || sale["payment_terms"] != nil {
		t.Fatalf("given = %v, sale = %v", given["payment_terms"], sale["payment_terms"])
	}
}

func setCompanySettings(t *testing.T, svc *DefaultService, ctx context.Context, settings map[string]any) {
	t.Helper()
	if _, err := svc.Repo().Update(ctx, "Company", "company-1", map[string]any{"settings": settings}); err != nil {
		t.Fatal(err)
	}
}
