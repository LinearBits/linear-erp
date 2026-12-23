package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/documents"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func paperFor(t *testing.T, h *returnHarness, kind string, row map[string]any) *paper {
	t.Helper()
	row["tenant_id"], row["company_id"] = "t1", "c1"
	p, err := h.svc.paperOf(testutil.ScopedContext(t, "t1", "c1", "u1", "manager"), paperKinds[kind], row)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func totalsText(totals []documents.Total) string {
	var out []string
	for _, total := range totals {
		out = append(out, total.Label+"="+total.Amount)
	}
	return strings.Join(out, "; ")
}

// A tax invoice names the seller's registered name, address and tax number and
// the customer's, and the tax of each rate it charges.
func TestInvoicePaperIsATaxInvoice(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	p := paperFor(t, h, "invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "invoice_number": "INV-7", "customer_id": "cust-1", "currency": "EGP",
		"invoice_date": "2026-12-02", "due_at": "2027-01-01", "payment_terms": "net_30", "customer_address": "4 River Road",
		"items": []any{
			map[string]any{"product_name": "Tea", "sku": "TEA-1", "quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0, "tax_amount": 14.0,
				"taxes": []any{map[string]any{"rule_id": "r1", "name": "VAT", "rate": 14.0, "amount": 14.0}}},
			map[string]any{"product_name": "Bread", "quantity": 1.0, "unit_price": 40.0, "subtotal": 40.0, "tax_amount": 2.0,
				"taxes": []any{map[string]any{"rule_id": "r2", "name": "VAT", "rate": 5.0, "amount": 2.0}}},
			map[string]any{"product_name": "Milk", "quantity": 1.0, "unit_price": 10.0, "subtotal": 10.0, "tax_amount": 1.4,
				"taxes": []any{map[string]any{"rule_id": "r1", "name": "VAT", "rate": 14.0, "amount": 1.4}}},
		},
		"subtotal": 150.0, "tax": 17.4, "total": 167.4, "amount_paid": 67.4, "balance_due": 100.0,
	})
	if got, want := totalsText(p.Totals), "Subtotal=EGP 150.00; VAT 14%=EGP 15.40; VAT 5%=EGP 2.00; Total=EGP 167.40"; got != want {
		t.Errorf("totals = %s, want %s", got, want)
	}
	if got, want := totalsText(p.settled), "Paid=EGP 67.40; Balance due=EGP 100.00"; got != want {
		t.Errorf("settled = %s, want %s", got, want)
	}
	seller := p.Seller.Name + "|" + strings.Join(p.Seller.Details, "|")
	if want := "Noor|Noor Trading LLC|12 Market Street, Cairo|shop@noor.example|Tax ID: TAX-123"; seller != want {
		t.Errorf("seller = %s, want %s", seller, want)
	}
	customer := p.Parties[0].Name + "|" + strings.Join(p.Parties[0].Details, "|")
	if want := "Ada|4 River Road|ada@example.com|Tax ID: 123-456-789"; customer != want {
		t.Errorf("customer = %s, want %s", customer, want)
	}
	if got := p.Lines.Rows[0].Cells[0].Detail; got != "TEA-1" || len(p.Lines.Columns) != 4 {
		t.Errorf("line detail %q in %d columns, want the code and no discount column", got, len(p.Lines.Columns))
	}
	var facts []string
	for _, f := range p.Facts {
		facts = append(facts, f.Label+"="+f.Value)
	}
	if got, want := strings.Join(facts, "; "), "Date=2 Dec 2026; Due=1 Jan 2027; Payment terms=Net 30"; got != want {
		t.Errorf("facts = %s, want %s", got, want)
	}
}

// A split that does not come to the document's tax is not shown: the paper
// never lists taxes that add up to something else.
func TestTaxIsOneLineWhenItsSplitDoesNotAddUp(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	p := paperFor(t, h, "quotation", map[string]any{
		"quotation_number": "QT-1", "status": "draft", "currency": "EGP", "total": 114.0, "tax_amount": 14.0,
		"items": []any{map[string]any{"product_name": "Tea", "quantity": 1.0, "unit_price": 100.0, "subtotal": 100.0,
			"taxes": []any{map[string]any{"name": "VAT", "rate": 14.0, "amount": 13.0}}}},
	})
	if got, want := totalsText(p.Totals), "Subtotal=EGP 100.00; Tax=EGP 14.00; Total=EGP 114.00"; got != want {
		t.Errorf("totals = %s, want %s", got, want)
	}
	if p.Mark != "Draft" {
		t.Errorf("a draft is marked %q", p.Mark)
	}
}

// An invoice of a till sale stores its lines and its subtotal another way.
func TestPaperSaysWhenThePriceHoldsTheTax(t *testing.T) {
	titles := func(line map[string]any) string {
		lines, err := paperLines([]any{line}, true)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, column := range linesTable(lines, func(v float64) string { return fmt.Sprint(v) }).Columns {
			out = append(out, column.Title)
		}
		return strings.Join(out, " ")
	}
	for name, c := range map[string]struct {
		line map[string]any
		want string
	}{
		"tax in the price":              {map[string]any{"quantity": 1.0, "unit_price": 5700.0, "subtotal": 5000.0, "tax_amount": 700.0}, "Item Qty Price incl. tax Before tax"},
		"tax in the price and discount": {map[string]any{"quantity": 2.0, "unit_price": 60.0, "discount": 6.0, "subtotal": 100.0, "tax_amount": 14.0}, "Item Qty Price incl. tax Discount Before tax"},
		"tax on top":                    {map[string]any{"quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0, "tax_amount": 14.0}, "Item Qty Price Amount"},
		"a till's price with its tax":   {map[string]any{"quantity": 2.0, "unit_price": 40.0, "line_total": 80.0, "discount_total": 20.0, "tax_total": 14.0}, "Item Qty Price incl. tax Before tax"},
		"no tax":                        {map[string]any{"quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0}, "Item Qty Price Amount"},
	} {
		if got := titles(c.line); got != c.want {
			t.Errorf("%s: columns = %q, want %q", name, got, c.want)
		}
	}
}

func TestTillInvoicePaperAddsUp(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	p := paperFor(t, h, "invoice", map[string]any{
		"invoice_type": "sales", "status": "paid", "invoice_number": "INV-8", "currency": "EGP", "customer_name": "Walk-in",
		"items": []any{map[string]any{"name": "Latte", "quantity": 2.0, "unit_price": 45.0, "line_total": 90.0, "discount_total": 10.0, "tax_total": 12.6,
			"serial_numbers": []any{"SN-1"}, "batches": []any{map[string]any{"batch_number": "B7", "quantity": 2.0}}}},
		"subtotal": 100.0, "discount": 10.0, "tax": 12.6, "total": 102.6,
	})
	if got, want := totalsText(p.Totals), "Subtotal=EGP 100.00; Discount=-EGP 10.00; Tax=EGP 12.60; Total=EGP 102.60"; got != want {
		t.Errorf("totals = %s, want %s", got, want)
	}
	cells := p.Lines.Rows[0].Cells
	if cells[0].Text != "Latte" || cells[0].Detail != "Serial SN-1 · Batch B7 × 2" || cells[len(cells)-1].Text != "EGP 100.00" {
		t.Errorf("line = %+v", cells)
	}
}

func TestCreditNotePaperSaysWhatItCredits(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	p := paperFor(t, h, "invoice", map[string]any{
		"invoice_type": "credit_note", "status": "voided", "invoice_number": "CN-1", "currency": "EGP", "reference": "INV-7", "notes": "Damaged", "total": 10.0,
	})
	if p.Title != "Credit note" || p.Mark != "Voided" || p.Parties[0].Label != "Credit to" || len(p.settled) != 0 ||
		p.Facts[0] != (documents.Fact{Label: "Credits invoice", Value: "INV-7"}) || p.Sections[0] != (documents.Section{Title: "Reason", Text: "Damaged"}) {
		t.Errorf("credit note = %+v", p.Document)
	}
}

func TestStatementPaper(t *testing.T) {
	d := statementDocument(&plugincaps.FinanceCustomerStatement{
		CustomerName: "Ada", Currency: "KWD", Decimals: 3, From: "2026-10-01", To: "2026-12-31", OpeningBalance: 5, ClosingBalance: 12.5,
		Lines: []plugincaps.FinanceStatementLine{
			{Date: "2026-11-02", Description: "Invoice", Number: "INV-1", DueDate: "2026-12-02", Debit: 10, Balance: 15},
			{Date: "2026-11-05", Description: "Payment received", Credit: 2.5, Balance: 12.5},
		},
		Aging: plugincaps.FinanceStatementAging{Current: 2.5, Over90: 10},
	}, map[string]any{"name": "Noor"}, map[string]any{"tax_id": "9"})
	html, err := d.HTML(documents.Email{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Noor", "Ada", "Tax ID: 9", "1 Oct 2026 to 31 Dec 2026", "Balance brought forward", "KWD 5.000", "Invoice INV-1", "Due 2 Dec 2026",
		"KWD 10.000", "KWD 2.500", "KWD 12.500", "Balance due", "Over 90 days",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the statement lacks %q", want)
		}
	}
	if file, err := d.File(); err != nil || file.Name != "Statement of account.pdf" || len(file.Content) == 0 {
		t.Errorf("file = %v, %v", file, err)
	}
}

// A line in packs reads in packs at the price of one, not as its units.
func TestPaperLinesInPacks(t *testing.T) {
	lines, err := paperLines([]any{map[string]any{
		"product_name": "Cola", "quantity": 24.0, "unit_price": 2.0833, "discount": 10.0, "discount_type": "percent",
		"unit_of_measure": "Case", "units_per_pack": 12.0, "pack_quantity": 2.0, "pack_price": 25.0,
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if l := lines[0]; l.Quantity != 2 || l.Unit != "Case of 12" || l.UnitPrice != 25 || l.Net != 45 {
		t.Fatalf("line = %+v, want 2 cases of 12 at 25 less 10%%", l)
	}
}
