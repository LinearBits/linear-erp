package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestCreditCountsOnlyIssuedNotes(t *testing.T) {
	for status, want := range map[string]bool{
		"draft": false, "cancelled": false, "voided": false,
		"sent": true, "issued": true, "partially_paid": true, "paid": true, "overdue": true,
	} {
		if got := creditCounts(status); got != want {
			t.Errorf("creditCounts(%q) = %v, want %v", status, got, want)
		}
	}
}

func TestCreditNoteCreditsItsOwnKind(t *testing.T) {
	if creditedKindOf(invoicekind.SalesCredit) != invoicekind.Sales {
		t.Fatal("a sales credit note credits a sales invoice")
	}
	if creditedKindOf(invoicekind.PurchaseCredit) != invoicekind.Purchase {
		t.Fatal("a supplier credit note credits a supplier bill")
	}
}

func TestReturnedBeyondInvoicedCountsEarlierNotes(t *testing.T) {
	invoice := []any{
		map[string]any{"product_id": "knife", "quantity": 5.0},
		map[string]any{"product_id": "sheet", "variant_id": "double", "quantity": 4.0},
	}
	note := func(product, variant string, qty float64, restock bool) []any {
		return []any{map[string]any{"product_id": product, "variant_id": variant, "quantity": qty, "restock": restock, "product_name": "Chef knife"}}
	}
	before := restockedQuantities(note("knife", "", 1, true))
	if name, over := returnedBeyondInvoiced(invoice, before, note("knife", "", 5, true)); !over || name != "Chef knife" {
		t.Fatalf("1 + 5 knives returned of 5 sold passed (over=%v name=%q)", over, name)
	}
	if _, over := returnedBeyondInvoiced(invoice, before, note("knife", "", 4, true)); over {
		t.Fatal("1 + 4 knives of 5 sold was refused")
	}
	if _, over := returnedBeyondInvoiced(invoice, before, note("knife", "", 9, false)); over {
		t.Fatal("a reprice line (no goods back) was capped by quantity")
	}
	if _, over := returnedBeyondInvoiced(invoice, nil, note("sheet", "single", 1, true)); !over {
		t.Fatal("a variant the invoice never sold was restocked")
	}
	// A booking's fee names a product and hands nothing over.
	fee := []any{map[string]any{"product_id": "knife", "quantity": 1.0, "no_stock": true}}
	if _, over := returnedBeyondInvoiced(fee, nil, note("knife", "", 1, true)); !over {
		t.Fatal("a knife that never left came back from a fee invoice")
	}
	if _, over := returnedBeyondInvoiced(fee, nil, note("knife", "", 1, false)); over {
		t.Fatal("crediting a fee without goods was refused")
	}
}

// The last of three part credit notes on a tax-exclusive invoice of 1.00 +
// 0.14 carries 0.05 of tax by its own rounding, one minor unit more than the
// invoice has left: the excess comes off the note's tax, its line and its
// rule, so the note totals exactly what is left.
func TestTrimCreditNoteTax(t *testing.T) {
	doc := map[string]any{
		"subtotal": 0.33, "tax": 0.05, "total": 0.38, "amount_paid": 0.0, "balance_due": 0.38,
		"items": []map[string]any{
			{"product_id": "p-exempt", "subtotal": 0.0, "tax_amount": 0.0},
			{"product_id": "p", "subtotal": 0.33, "tax_amount": 0.05,
				"taxes": []any{map[string]any{"rule_id": "vat", "rate": 14.0, "amount": 0.05}}},
		},
	}
	if !trimCreditNoteTax(doc, 0.01, 2) {
		t.Fatal("a one-unit excess was not trimmed")
	}
	if doc["tax"] != 0.04 || doc["total"] != 0.37 || doc["balance_due"] != 0.37 {
		t.Fatalf("after the trim: tax %v total %v, want 0.04 and 0.37", doc["tax"], doc["total"])
	}
	items := doc["items"].([]any)
	line := items[1].(map[string]any)
	if line["tax_amount"] != 0.04 || line["taxes"].([]any)[0].(map[string]any)["amount"] != 0.04 {
		t.Fatalf("line after the trim: %+v", line)
	}
	if items[0].(map[string]any)["tax_amount"] != 0.0 {
		t.Fatalf("the untaxed line changed: %+v", items[0])
	}
	// More excess than the note has tax is not rounding: left for the cap to refuse.
	big := map[string]any{"tax": 0.05, "total": 0.38, "items": []any{map[string]any{"tax_amount": 0.05}}}
	if trimCreditNoteTax(big, 0.06, 2) || big["total"] != 0.38 {
		t.Fatalf("an excess above the note's tax was trimmed: %+v", big)
	}
	if trimCreditNoteTax(map[string]any{"tax": 0.0, "total": 5.0}, 0.01, 2) {
		t.Fatal("a note without tax was trimmed")
	}
}

// A credit note puts goods back only against the invoice they were sold on,
// and never against a POS sale's invoice: those goods come back with a POS
// return, which the credit cap cannot see.
func TestGuardCreditNoteRestock(t *testing.T) {
	mock := newCompanyMock()
	mock.ListFilterFunc = func(_ string, f map[string]any, rows []map[string]any) []map[string]any {
		var out []map[string]any
		for _, r := range rows {
			if id, ok := f["id"]; !ok || r["id"] == id {
				out = append(out, r)
			}
		}
		return out
	}
	mock.Seed("Invoice", map[string]any{"id": "inv-web", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales"})
	mock.Seed("Invoice", map[string]any{"id": "inv-pos", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "sale_id": "sale-1"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	restock := []any{map[string]any{"product_id": "p1", "quantity": 1.0, "restock": true}}
	keep := []any{map[string]any{"product_id": "p1", "quantity": 1.0}}
	cases := []struct {
		name     string
		credited string
		items    []any
		refused  bool
	}{
		{"restock against the invoice sold on", "inv-web", restock, false},
		{"restock naming no invoice", "", restock, true},
		{"restock against a POS sale's invoice", "inv-pos", restock, true},
		{"no restock against a POS sale's invoice", "inv-pos", keep, false},
	}
	for _, tc := range cases {
		note := map[string]any{"id": "cn-1", "invoice_type": "credit_note", "credited_invoice_id": tc.credited, "items": tc.items}
		err := svc.guardCreditNoteRestock(ctx, "t1", "c1", note)
		if tc.refused != apperr.IsBadRequest(err) || (!tc.refused && err != nil) {
			t.Errorf("%s: err = %v, refused want %v", tc.name, err, tc.refused)
		}
	}
}

// An excess larger than any one rule's tax is spread across the line's
// rules, so they still sum to the line's trimmed tax.
func TestTrimCreditNoteTaxSpreadsAcrossRules(t *testing.T) {
	doc := map[string]any{
		"tax": 0.06, "total": 1.06,
		"items": []any{map[string]any{"tax_amount": 0.06, "taxes": []any{
			map[string]any{"rule_id": "a", "amount": 0.02},
			map[string]any{"rule_id": "b", "amount": 0.02},
			map[string]any{"rule_id": "c", "amount": 0.02},
		}}},
	}
	if !trimCreditNoteTax(doc, 0.04, 2) {
		t.Fatal("a 0.04 excess on 0.06 of tax was not trimmed")
	}
	line := doc["items"].([]any)[0].(map[string]any)
	var sum int64
	for _, r := range line["taxes"].([]any) {
		a := money.ToMinor(r.(map[string]any)["amount"].(float64), 2)
		if a < 0 {
			t.Fatalf("a rule went negative: %+v", line)
		}
		sum += a
	}
	if line["tax_amount"] != 0.02 || sum != 2 {
		t.Fatalf("line tax %v, rules sum %d minor; want 0.02 and 2", line["tax_amount"], sum)
	}
}
