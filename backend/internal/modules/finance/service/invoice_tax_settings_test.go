package service

import "testing"

// A tax-exempt customer's invoice charges no tax; a customer who is not
// exempt pays the 14% as before.
func TestInvoiceForTaxExemptCustomerChargesNoTax(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	for id, exempt := range map[string]bool{"exempt-1": true, "regular-1": false} {
		if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{"id": id, "tenant_id": "tenant-1", "company_id": "company-1", "full_name": id, "tax_exempt": exempt}); err != nil {
			t.Fatal(err)
		}
	}
	items := []any{map[string]any{"product_id": "p1", "quantity": 2, "unit_price": 50}}
	exempt, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "exempt-1", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if exempt["subtotal"] != 100.0 || exempt["tax"] != 0.0 || exempt["total"] != 100.0 {
		t.Fatalf("exempt invoice subtotal/tax/total = %v/%v/%v, want 100/0/100", exempt["subtotal"], exempt["tax"], exempt["total"])
	}
	regular, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "regular-1", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if regular["tax"] != 14.0 || regular["total"] != 114.0 {
		t.Fatalf("regular invoice tax/total = %v/%v, want 14/114", regular["tax"], regular["total"])
	}
}

// With "supplier prices include tax" on, a bill backs the VAT out of its
// lines instead of adding it on top; sales invoices are unaffected.
func TestBillWithSupplierPricesIncludingTax(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "SystemSetting", map[string]any{
		"tenant_id": "tenant-1", "company_id": "company-1", "category": "tax",
		"setting_key": "purchase_prices_include_tax", "setting_value": "true", "data_type": "boolean",
	}); err != nil {
		t.Fatal(err)
	}
	items := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 114}}
	bill, err := svc.Invoices().Create(ctx, map[string]any{"supplier_id": "supplier-1", "invoice_type": "purchase", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if bill["subtotal"] != 100.0 || bill["tax"] != 14.0 || bill["total"] != 114.0 {
		t.Fatalf("bill subtotal/tax/total = %v/%v/%v, want 100/14/114", bill["subtotal"], bill["tax"], bill["total"])
	}
	sale, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": items})
	if err != nil {
		t.Fatal(err)
	}
	if sale["subtotal"] != 114.0 || sale["tax"] != 15.96 || sale["total"] != 129.96 {
		t.Fatalf("sales invoice subtotal/tax/total = %v/%v/%v, want 114/15.96/129.96", sale["subtotal"], sale["tax"], sale["total"])
	}
}
