package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
)

// A credit note gives back the tax its invoice charged: 5% then, though
// the catalog's rate is 14% now and the customer has since become exempt;
// a line the invoice did not tax stays untaxed, and a line that names no
// invoice line follows today's rules (none, for an exempt customer).
func TestCreditNoteCarriesTheInvoiceTax(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	if _, err := repo.Create(ctx, "Customer", map[string]any{"id": "customer-1", "tenant_id": "tenant-1", "company_id": "company-1", "tax_exempt": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, "Invoice", map[string]any{
		"id": "original", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_type": "sales",
		"items": []map[string]any{
			{"product_id": "p1", "quantity": 2, "unit_price": 50, "subtotal": 100, "tax_amount": 5,
				"taxes": []map[string]any{{"rule_id": "vat-old", "name": "VAT", "rate": 5, "amount": 5}}},
			{"product_id": "p2", "quantity": 1, "unit_price": 10, "subtotal": 10, "tax_amount": 0},
		},
	}); err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		"invoice_type": invoicekind.TypeCreditNote, "credited_invoice_id": "original", "customer_id": "customer-1",
		"items": []map[string]any{
			{"product_id": "p1", "quantity": 1, "unit_price": 50, "credited_invoice_line": 0},
			{"product_id": "p2", "quantity": 1, "unit_price": 10, "credited_invoice_line": 1},
			{"product_id": "p1", "quantity": 1, "unit_price": 20},
		},
	}
	if err := svc.priceInvoice(ctx, doc); err != nil {
		t.Fatal(err)
	}
	items := doc["items"].([]map[string]any)
	if doc["tax"] != 2.5 || items[0]["tax_amount"] != 2.5 || items[1]["tax_amount"] != 0.0 || items[2]["tax_amount"] != 0.0 {
		t.Fatalf("tax = %v, lines = %v / %v / %v; want 2.5 carried at 5%%", doc["tax"], items[0]["tax_amount"], items[1]["tax_amount"], items[2]["tax_amount"])
	}
	rules, _ := items[0]["taxes"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["rule_id"] != "vat-old" {
		t.Fatalf("carried rules = %v, want the invoice's vat-old rule", items[0]["taxes"])
	}
}

func TestCarriedTaxOf(t *testing.T) {
	t.Parallel()
	vat := []docpricing.RuleTax{{RuleID: "vat", Rate: 14, Amount: 13.99}}
	cases := []struct {
		name     string
		line     invoiceLine
		discount float64
		rate     float64
		ok       bool
	}{
		{"untaxed line", invoiceLine{Subtotal: 10}, 0, 0, true},
		{"rules match the amounts", invoiceLine{Subtotal: 99.95, TaxAmount: 13.99, Taxes: vat}, 0, 14, true},
		{"header discount: the rules' rate", invoiceLine{Subtotal: 100, TaxAmount: 12.6, Taxes: vat}, 10, 14, true},
		{"product rate without a rule", invoiceLine{Subtotal: 200, TaxAmount: 10}, 0, 5, true},
		{"no rule and a header discount", invoiceLine{Subtotal: 200, TaxAmount: 9}, 20, 0, false},
	}
	for _, c := range cases {
		got, ok := carriedTaxOf(c.line, c.discount)
		if ok != c.ok || (ok && got.rate != c.rate) {
			t.Errorf("%s: rate=%v ok=%v, want %v %v", c.name, got.rate, ok, c.rate, c.ok)
		}
	}
}
