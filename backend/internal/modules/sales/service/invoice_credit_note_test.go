package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// vat14 taxes each line's net at 14%, added on top, as a company's tax
// engine would.
func vat14(_ context.Context, lines []docpricing.Line, nets []float64, _ bool) ([]plugincaps.LineTax, error) {
	out := make([]plugincaps.LineTax, len(lines))
	for i, net := range nets {
		out[i] = plugincaps.LineTax{Tax: money.Round(net*0.14, 2), Rate: 14}
	}
	return out, nil
}

func priceDoc(t *testing.T, items []map[string]any, discount float64) docpricing.Result {
	t.Helper()
	lines := make([]docpricing.Line, len(items))
	for i, item := range items {
		lines[i] = docpricing.Line{
			Quantity: conv.ToFloat64(item["quantity"]), UnitPrice: conv.ToFloat64(item["unit_price"]),
			Discount: conv.ToFloat64(item["discount"]), DiscountType: crud.Stringify(item["discount_type"]),
		}
	}
	priced, err := docpricing.Price(context.Background(), lines, discount, docpricing.Pricing{Decimals: 2}, vat14)
	if err != nil {
		t.Fatal(err)
	}
	return priced
}

// creditNoteFinance stands in for the finance invoice service: it prices the
// credit note as the invoice hooks do, refuses one past what is left of the
// invoice, stores it, and applies an issued one to the invoice it credits.
type creditNoteFinance struct {
	t     *testing.T
	repo  *testutil.MockEntityRepository
	calls int
	got   map[string]any
}

func (f *creditNoteFinance) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	f.calls++
	f.got = data
	priced := priceDoc(f.t, data["items"].([]map[string]any), conv.ToFloat64(data["discount"]))
	invoiceID := crud.Stringify(data["credited_invoice_id"])
	invoice, err := f.repo.Get(ctx, "Invoice", invoiceID)
	if err != nil {
		return nil, err
	}
	credited, creditedNet := 0.0, 0.0
	rows, _ := f.repo.ListData(ctx, "Invoice", map[string]any{"credited_invoice_id": invoiceID}, 100, 0)
	for _, row := range rows {
		if creditNoteCounts(crud.Stringify(row["status"])) {
			credited += conv.ToFloat64(row["total"])
			creditedNet += conv.ToFloat64(row["subtotal"])
		}
	}
	// Tax rounded note by note may come to a cent more than the invoice's;
	// the note that is within what is left before tax gives back the tax left.
	over := money.ToMinor(credited+priced.Total, 2) - money.ToMinor(conv.ToFloat64(invoice["total"]), 2)
	if over > 0 && over <= int64(len(priced.Lines)) &&
		money.ToMinor(creditedNet+priced.Subtotal, 2) <= money.ToMinor(conv.ToFloat64(invoice["subtotal"]), 2) {
		priced.Tax = money.Round(priced.Tax-money.FromMinor(over, 2), 2)
		priced.Total = money.Round(priced.Total-money.FromMinor(over, 2), 2)
		over = 0
	}
	if over > 0 {
		return nil, apperr.Validation("past what is left of the invoice")
	}
	due := conv.ToFloat64(invoice["balance_due"])
	applied := min(priced.Total, due)
	if data["status"] == "draft" {
		applied = 0
	}
	if _, err := f.repo.Update(ctx, "Invoice", invoiceID, map[string]any{
		"balance_due": money.Round(due-applied, 2), "amount_paid": money.Round(conv.ToFloat64(invoice["amount_paid"])+applied, 2),
	}); err != nil {
		return nil, err
	}
	note := map[string]any{}
	for k, v := range data {
		note[k] = v
	}
	note["id"] = fmt.Sprintf("cn-%d", f.calls)
	note["tenant_id"], note["company_id"] = "t1", "c1"
	note["invoice_number"] = fmt.Sprintf("CN-%06d", f.calls)
	note["subtotal"], note["tax"], note["total"] = priced.Subtotal, priced.Tax, priced.Total
	note["amount_paid"], note["balance_due"] = applied, money.Round(priced.Total-applied, 2)
	f.repo.Seed("Invoice", note)
	return note, nil
}

// An invoice for three knives at 10 less 1 and a setup at 50, less 7.90 off
// the invoice, with 14% tax added: 71.10 + 9.95 = 81.05, unpaid.
func creditNoteFixture(t *testing.T) (*DefaultService, *testutil.MockEntityRepository, *creditNoteFinance, context.Context, map[string]any) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	items := []map[string]any{
		{"product_id": "p1", "variant_id": "v1", "product_name": "Chef knife", "sku": "KN-1", "quantity": 3.0,
			"unit_price": 10.0, "discount": 1.0, "warehouse_id": "wh-1"},
		{"product_id": "", "description": "Setup", "quantity": 1.0, "unit_price": 50.0},
	}
	priced := priceDoc(t, items, 7.9)
	invoice := map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "sent",
		"invoice_number": "INV-0042", "customer_id": "cust-1", "customer_name": "Ada", "currency": "EUR",
		"items": []any{items[0], items[1]}, "discount": 7.9,
		"subtotal": priced.Subtotal, "tax": priced.Tax, "total": priced.Total,
		"amount_paid": 0.0, "balance_due": priced.Total,
	}
	repo.Seed("Invoice", invoice)
	port := crud.NewCRUDPort(repo)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: port, Registry: salesTestRegistry(port), EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}), newMockSaleStore(repo))
	finance := &creditNoteFinance{t: t, repo: repo}
	svc.orderInvoiceCreator = finance
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	return svc, repo, finance, ctx, invoice
}

func amountOf(v float64) *float64 { return &v }

func TestIssueCreditNoteCreditsTheWholeInvoice(t *testing.T) {
	svc, repo, finance, ctx, invoice := creditNoteFixture(t)
	out, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: " Order cancelled "})
	if err != nil {
		t.Fatal(err)
	}
	got := finance.got
	if got["invoice_type"] != "credit_note" || got["status"] != "sent" || got["credited_invoice_id"] != "inv-1" ||
		got["customer_id"] != "cust-1" || got["currency"] != "EUR" || got["reference"] != "INV-0042" || got["notes"] != "Order cancelled" {
		t.Fatalf("header = %+v", got)
	}
	if got["discount"] != 7.9 {
		t.Fatalf("discount = %v, want the invoice's 7.90", got["discount"])
	}
	lines := got["items"].([]map[string]any)
	if len(lines) != 2 || lines[0]["quantity"] != 3.0 || lines[0]["unit_price"] != 10.0 || lines[0]["discount"] != 1.0 ||
		lines[0]["product_id"] != "p1" || lines[0]["variant_id"] != "v1" || lines[0]["restock"] != nil {
		t.Fatalf("knife line = %+v", lines[0])
	}
	if lines[1]["description"] != "Setup" || lines[1]["unit_price"] != 50.0 || lines[1]["discount"] != nil {
		t.Fatalf("setup line = %+v", lines[1])
	}
	// The note posts what the invoice posted: the same revenue, tax and receivable.
	note := priceDoc(t, lines, conv.ToFloat64(got["discount"]))
	if note.Subtotal != invoice["subtotal"] || note.Tax != invoice["tax"] || note.Total != invoice["total"] {
		t.Fatalf("note %v + %v = %v, invoice %v + %v = %v", note.Subtotal, note.Tax, note.Total, invoice["subtotal"], invoice["tax"], invoice["total"])
	}
	if out.CreditNoteNumber != "CN-000001" || out.Total != 81.05 || out.AppliedToInvoice != 81.05 || out.InvoiceBalance != 0 || out.OnAccount != 0 {
		t.Fatalf("result = %+v", out)
	}
	if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "again"}); err == nil ||
		!strings.Contains(err.Error(), "already fully credited") {
		t.Fatalf("second full credit: %v", err)
	}
	if fresh, _ := repo.Get(ctx, "Invoice", "inv-1"); fresh["balance_due"] != 0.0 {
		t.Fatalf("invoice balance = %v", fresh["balance_due"])
	}
}

func TestIssueCreditNoteCreditsPartOfTheLines(t *testing.T) {
	svc, _, finance, ctx, _ := creditNoteFixture(t)
	out, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "One knife back, setup was short", Lines: []CreditNoteLineInput{
		{Line: 0, Quantity: 1, Restock: true},
		{Line: 1, Quantity: 1, Amount: amountOf(20)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	lines := finance.got["items"].([]map[string]any)
	// One knife is a third of 29.00; the setup gives back 20 of its 50.
	if lines[0]["quantity"] != 1.0 || lines[0]["discount"] != 0.33 || lines[0]["restock"] != true || lines[0]["warehouse_id"] != "wh-1" {
		t.Fatalf("knife line = %+v", lines[0])
	}
	if lines[1]["quantity"] != 1.0 || lines[1]["unit_price"] != 50.0 || lines[1]["discount"] != 30.0 {
		t.Fatalf("setup line = %+v", lines[1])
	}
	// 29.67 of the invoice's 79.00 of lines carries 2.97 of its 7.90 discount.
	if finance.got["discount"] != 2.97 {
		t.Fatalf("discount = %v, want 2.97", finance.got["discount"])
	}
	// 26.70 + 14% = 30.44 comes off the 81.05 owed.
	if out.Total != 30.44 || out.AppliedToInvoice != 30.44 || out.InvoiceBalance != 50.61 || out.OnAccount != 0 {
		t.Fatalf("result = %+v", out)
	}
}

// Whoever may not issue a credit note saves it as a draft for somebody who may.
// It credits nothing until then.
func TestIssueCreditNoteAsADraft(t *testing.T) {
	svc, repo, finance, ctx, _ := creditNoteFixture(t)
	got, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "Too blunt", Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	invoice, err := repo.Get(ctx, "Invoice", "inv-1")
	if err != nil {
		t.Fatal(err)
	}
	if finance.got["status"] != "draft" || finance.got["notes"] != "Too blunt" {
		t.Errorf("saved %v", finance.got)
	}
	if got.CreditNoteID == "" || got.AppliedToInvoice != 0 || got.AppliedElsewhere != 0 || got.OnAccount != 0 ||
		got.InvoiceBalance != conv.ToFloat64(invoice["balance_due"]) {
		t.Errorf("answered %+v, and the invoice still owes %v", got, invoice["balance_due"])
	}
}

func TestIssueCreditNoteKeepsCreditsOnTheirOriginalLine(t *testing.T) {
	svc, repo, finance, ctx, _ := creditNoteFixture(t)
	lines := []map[string]any{
		{"product_id": "p1", "product_name": "Knife", "quantity": 1.0, "unit_price": 10.0, "warehouse_id": "wh-1"},
		{"product_id": "p1", "product_name": "Knife", "quantity": 1.0, "unit_price": 20.0, "warehouse_id": "wh-2"},
	}
	priced := priceDoc(t, lines, 0)
	if _, err := repo.Update(ctx, "Invoice", "inv-1", map[string]any{
		"items": lines, "discount": 0, "subtotal": priced.Subtotal, "tax": priced.Tax,
		"total": priced.Total, "balance_due": priced.Total,
	}); err != nil {
		t.Fatal(err)
	}
	req := IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "Returned", Lines: []CreditNoteLineInput{
		{Line: 1, Quantity: 1, Amount: amountOf(15), Restock: true},
	}}
	if _, err := svc.IssueCreditNote(ctx, req); err != nil {
		t.Fatal(err)
	}
	req.Lines[0].Amount = amountOf(5)
	if _, err := svc.IssueCreditNote(ctx, req); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "put back in stock") {
		t.Fatalf("another restock of the same line should be refused: %v", err)
	}
	req.Lines[0].Line = 0
	req.Lines[0].Amount = nil
	out, err := svc.IssueCreditNote(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	remaining := finance.got["items"].([]map[string]any)
	if out.Total != 11.4 || remaining[0]["warehouse_id"] != "wh-1" {
		t.Fatalf("credit = %+v, items = %+v", out, remaining)
	}
	req.Lines[0] = CreditNoteLineInput{Line: 1, Quantity: 1}
	out, err = svc.IssueCreditNote(ctx, req)
	if err != nil || out.Total != 5.7 {
		t.Fatalf("credit of the remaining amount = %+v, err = %v", out, err)
	}
}

// Knives credited one at a time give back 9.67, 9.67 and the 9.66 left, and
// the note that credits the last of the invoice takes the rest of its
// discount: the notes add up to the invoice before tax.
func TestIssueCreditNotePartsAddUpToTheInvoice(t *testing.T) {
	svc, repo, finance, ctx, invoice := creditNoteFixture(t)
	want := []float64{0.33, 0.33, 0.34}
	for i, discount := range want {
		if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "returned", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}}); err != nil {
			t.Fatalf("knife %d: %v", i+1, err)
		}
		if got := finance.got["items"].([]map[string]any)[0]["discount"]; got != discount {
			t.Fatalf("knife %d line discount = %v, want %v", i+1, got, discount)
		}
	}
	if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "returned", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}}); err == nil ||
		!strings.Contains(err.Error(), "already fully credited") {
		t.Fatalf("a fourth knife: %v", err)
	}
	if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "setup", Lines: []CreditNoteLineInput{{Line: 1, Quantity: 1}}}); err != nil {
		t.Fatal(err)
	}
	notes, _ := repo.ListData(ctx, "Invoice", map[string]any{"credited_invoice_id": "inv-1"}, 10, 0)
	var subtotal, discount float64
	for _, note := range notes {
		subtotal += conv.ToFloat64(note["subtotal"])
		discount += conv.ToFloat64(note["discount"])
	}
	if money.Round(subtotal, 2) != invoice["subtotal"] || money.Round(discount, 2) != 7.9 {
		t.Fatalf("notes credit %v before tax with %v discount, invoice %v with 7.90", subtotal, discount, invoice["subtotal"])
	}
}

func TestIssueCreditNoteRefusesOverCredit(t *testing.T) {
	svc, repo, finance, ctx, _ := creditNoteFixture(t)
	// An earlier note took two knives (19.34 of the 29.00); a cancelled one counts for nothing.
	repo.Seed("Invoice", map[string]any{
		"id": "cn-old", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "status": "sent",
		"credited_invoice_id": "inv-1", "total": 20.06, "discount": 0.0,
		"items": []any{map[string]any{"product_id": "p1", "variant_id": "v1", "quantity": 2.0, "unit_price": 10.0, "discount": 0.66}},
	}, map[string]any{
		"id": "cn-void", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "status": "cancelled",
		"credited_invoice_id": "inv-1", "total": 81.05,
		"items": []any{map[string]any{"product_id": "p1", "variant_id": "v1", "quantity": 3.0, "unit_price": 10.0}},
	})
	for name, tc := range map[string]struct {
		line CreditNoteLineInput
		want string
	}{
		"more knives than are left":     {CreditNoteLineInput{Line: 0, Quantity: 2}, "only 1 of Chef knife is left"},
		"more than is left of the line": {CreditNoteLineInput{Line: 0, Quantity: 1, Amount: amountOf(9.67)}, "only EUR 9.66 is left to credit on Chef knife"},
		"more setup than was sold":      {CreditNoteLineInput{Line: 1, Quantity: 2}, "INV-0042 sold 1 of Setup"},
		"a service back to stock":       {CreditNoteLineInput{Line: 1, Quantity: 1, Restock: true}, "Setup is not a product"},
		"a line the invoice lacks":      {CreditNoteLineInput{Line: 5, Quantity: 1}, "line 6 is not on INV-0042"},
		"no quantity":                   {CreditNoteLineInput{Line: 0, Quantity: 0}, "quantity greater than zero"},
		"no amount":                     {CreditNoteLineInput{Line: 0, Quantity: 1, Amount: amountOf(0)}, "amount greater than zero"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "r", Lines: []CreditNoteLineInput{tc.line}})
			if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
	_, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "r", Lines: []CreditNoteLineInput{{Line: 1, Quantity: 1}, {Line: 1, Quantity: 1}}})
	if err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Fatalf("a line twice: %v", err)
	}
	if finance.calls != 0 {
		t.Fatalf("issued %d credit notes past what is left", finance.calls)
	}
	// The knife left gives back exactly what is left of it.
	if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "r", Lines: []CreditNoteLineInput{{Line: 0, Quantity: 1}}}); err != nil {
		t.Fatal(err)
	}
	if got := finance.got["items"].([]map[string]any)[0]["discount"]; got != 0.34 {
		t.Fatalf("last knife discount = %v, want 0.34 (9.66 credited)", got)
	}
}

// A paid invoice owes nothing: the credit stays on the customer's account.
func TestIssueCreditNoteOnAPaidInvoiceLeavesCredit(t *testing.T) {
	svc, repo, _, ctx, invoice := creditNoteFixture(t)
	if _, err := repo.Update(ctx, "Invoice", "inv-1", map[string]any{"status": "paid", "amount_paid": invoice["total"], "balance_due": 0.0}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: "Goodwill", Lines: []CreditNoteLineInput{{Line: 1, Quantity: 1, Amount: amountOf(10)}}})
	if err != nil {
		t.Fatal(err)
	}
	// 10 less its 1.00 share of the discount, plus 14%: 10.26.
	if out.Total != 10.26 || out.OnAccount != 10.26 || out.AppliedToInvoice != 0 || out.AppliedElsewhere != 0 || out.InvoiceBalance != 0 {
		t.Fatalf("result = %+v", out)
	}
}

func TestIssueCreditNoteRefusesWhatCannotBeCredited(t *testing.T) {
	for name, tc := range map[string]struct {
		patch  map[string]any
		reason string
		want   string
	}{
		"a draft":             {map[string]any{"status": "draft"}, "r", "issue INV-0042 before crediting it"},
		"a cancelled invoice": {map[string]any{"status": "cancelled"}, "r", "INV-0042 is cancelled"},
		"a till sale":         {map[string]any{"sale_id": "sale-1"}, "r", "return at the till"},
		"a Stripe invoice":    {map[string]any{"external_source": "linear_learn_stripe"}, "r", "booked by another system"},
		"a credit note":       {map[string]any{"invoice_type": "credit_note"}, "r", "only a sales invoice"},
		"no reason":           {nil, "  ", "give the reason"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, finance, ctx, _ := creditNoteFixture(t)
			if tc.patch != nil {
				if _, err := repo.Update(ctx, "Invoice", "inv-1", tc.patch); err != nil {
					t.Fatal(err)
				}
			}
			_, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-1", Reason: tc.reason})
			if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if finance.calls != 0 {
				t.Fatal("a credit note was issued")
			}
		})
	}
	svc, _, _, ctx, _ := creditNoteFixture(t)
	if _, err := svc.IssueCreditNote(ctx, IssueCreditNoteRequest{InvoiceID: "inv-missing", Reason: "r"}); !apperr.IsNotFound(err) {
		t.Fatalf("missing invoice: %v", err)
	}
}

func TestRefuseCreditedSaleReturn(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo.Seed("Invoice", map[string]any{
		"id": "inv-sale", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "sale_id": "sale-1", "invoice_number": "INV-0007",
	}, map[string]any{
		"id": "cn-void", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "status": "cancelled",
		"credited_invoice_id": "inv-sale", "invoice_number": "CN-0001",
	})
	for i := range pagination.InternalScanBatch {
		repo.Seed("Invoice", map[string]any{
			"id": fmt.Sprintf("cn-draft-%04d", i), "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note",
			"status": "draft", "credited_invoice_id": "inv-sale",
		})
	}
	if err := refuseCreditedSaleReturn(ctx, port, "t1", "c1", "sale-1"); err != nil {
		t.Fatalf("a cancelled credit note refused the return: %v", err)
	}
	repo.Seed("Invoice", map[string]any{
		"id": "cn-live", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note", "status": "sent",
		"credited_invoice_id": "inv-sale", "invoice_number": "CN-0002",
	})
	err := refuseCreditedSaleReturn(ctx, port, "t1", "c1", "sale-1")
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "CN-0002") || !strings.Contains(err.Error(), "INV-0007") {
		t.Fatalf("err = %v, want the credited sale refused", err)
	}
	if err := refuseCreditedSaleReturn(ctx, port, "t1", "c1", "sale-2"); err != nil {
		t.Fatalf("another sale was refused: %v", err)
	}
}
