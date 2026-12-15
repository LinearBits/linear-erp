package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// creditKnivesInvoice makes inv-1 that many knives at 10.00, no discount.
func creditKnivesInvoice(t *testing.T, knives float64) (*DefaultService, *creditNoteFinance, func(IssueCreditNoteRequest) *IssueCreditNoteResult) {
	t.Helper()
	svc, repo, finance, ctx, _ := creditNoteFixture(t)
	lines := []map[string]any{{"product_id": "p1", "product_name": "Knife", "quantity": knives, "unit_price": 10.0}}
	priced := priceDoc(t, lines, 0)
	if _, err := repo.Update(ctx, "Invoice", "inv-1", map[string]any{
		"items": lines, "discount": 0, "subtotal": priced.Subtotal, "tax": priced.Tax,
		"total": priced.Total, "balance_due": priced.Total,
	}); err != nil {
		t.Fatal(err)
	}
	issue := func(req IssueCreditNoteRequest) *IssueCreditNoteResult {
		t.Helper()
		req.InvoiceID, req.Reason = "inv-1", "Test"
		out, err := svc.IssueCreditNote(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	return svc, finance, issue
}

// After a 2.00-a-knife allowance on all ten, one returned knife gives back
// the 8.00 it is still worth, not what is left of the whole line.
func TestIssueCreditNoteAfterAnAllowanceCreditsAUnitAtWhatIsLeft(t *testing.T) {
	_, finance, issue := creditKnivesInvoice(t, 10)
	issue(IssueCreditNoteRequest{Lines: []CreditNoteLineInput{{Line: 0, Quantity: 10, Amount: amountOf(20)}}})
	issue(IssueCreditNoteRequest{Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}})
	item := finance.got["items"].([]map[string]any)[0]
	if item["quantity"] != 1.0 || item["unit_price"] != 10.0 || item["discount"] != 2.0 {
		t.Fatalf("credited line = %+v, want 1 knife at 10.00 less 2.00", item)
	}
}

// Crediting everything left after a note that gave back 10.00 for five
// knives credits the 90.00 left on the five knives left, not their 50.00.
func TestIssueCreditNoteCreditsAllThatIsLeftAfterAPartAllowance(t *testing.T) {
	_, finance, issue := creditKnivesInvoice(t, 10)
	issue(IssueCreditNoteRequest{Lines: []CreditNoteLineInput{{Line: 0, Quantity: 5, Amount: amountOf(10)}}})
	issue(IssueCreditNoteRequest{})
	item := finance.got["items"].([]map[string]any)[0]
	if item["quantity"] != 5.0 || item["unit_price"] != 18.0 || item["discount"] != nil {
		t.Fatalf("credited line = %+v, want 5 knives at 18.00 (90.00)", item)
	}
}

// After a 2.00 price reduction on one of three knives at 10.00, one note
// credits the 28.00 left on the two knives not yet credited, as the form's
// "Credit all" asks (quantity 2, amount 28.00) or with the amount left out.
// The note line keeps naming the invoice line, so it carries its tax.
func TestIssueCreditNoteCreditsTheRestOfALinePartlyReducedInOneNote(t *testing.T) {
	for name, line := range map[string]CreditNoteLineInput{
		"amount given":      {Line: 0, Quantity: 2, Amount: amountOf(28)},
		"amount left out":   {Line: 0, Quantity: 2},
		"put back in stock": {Line: 0, Quantity: 2, Amount: amountOf(28), Restock: true},
	} {
		t.Run(name, func(t *testing.T) {
			svc, finance, issue := creditKnivesInvoice(t, 3)
			first := issue(IssueCreditNoteRequest{Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1, Amount: amountOf(2)}}})
			rest := issue(IssueCreditNoteRequest{Lines: []CreditNoteLineInput{line}})
			item := finance.got["items"].([]map[string]any)[0]
			if item["quantity"] != 2.0 || item["unit_price"] != 14.0 || item["discount"] != nil || item["credited_invoice_line"] != 0 {
				t.Fatalf("credited line = %+v, want 2 knives giving back 28.00 on invoice line 0", item)
			}
			if line.Restock != (item["restock"] == true) {
				t.Fatalf("restock = %v, want %v", item["restock"], line.Restock)
			}
			// 2.28 and 31.92 give back the invoice's 34.20; nothing is left.
			if first.Total != 2.28 || rest.Total != 31.92 || rest.InvoiceBalance != 0 {
				t.Fatalf("notes = %+v and %+v, want 2.28 and 31.92 settling the invoice", first, rest)
			}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			_, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "again", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}})
			if err == nil || !strings.Contains(err.Error(), "already fully credited") {
				t.Fatalf("a third note: %v", err)
			}
		})
	}
}
