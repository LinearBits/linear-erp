package service

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// cashierReceiptAuth is a cashier: it may use the till and view sales but not
// edit them, so it may reprint a copy but not re-send one.
type cashierReceiptAuth struct{ permissiveAuthPort }

func (cashierReceiptAuth) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "sale" && action == "edit" {
		return apperr.Forbidden("no sale:edit")
	}
	return nil
}

// noTillAccessAuth may view sales but not use the till.
type noTillAccessAuth struct{ permissiveAuthPort }

func (noTillAccessAuth) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "pos" && action == "access" {
		return apperr.Forbidden("no pos:access")
	}
	return nil
}

type sentEmail struct {
	to, subject, html string
	from, replyTo     string
	files             []email.Attachment
}

type fakeReceiptMailer struct{ sent []sentEmail }

type receiptPagedRowsCRUD struct {
	plugincaps.CRUDPort
	returnCalls, paymentCalls int
}

func (p *receiptPagedRowsCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	switch entity {
	case "Return":
		p.returnCalls++
		if offset == 0 {
			rows := make([]map[string]any, limit)
			for i := range rows {
				rows[i] = map[string]any{"status": "completed", "total": 1.0}
			}
			return rows, int64(limit) + 2, nil
		}
		return []map[string]any{
			{"status": "completed", "total": 2.0},
			{"status": "cancelled", "total": 100.0},
		}, int64(limit) + 2, nil
	case "Payment":
		p.paymentCalls++
		if offset == 0 {
			rows := make([]map[string]any, limit)
			for i := range rows {
				rows[i] = map[string]any{"payment_method": "cash", "amount": 1.0, "status": "completed"}
			}
			return rows, int64(limit) + 1, nil
		}
		return []map[string]any{{"payment_method": "card", "amount": 2.0, "status": "completed"}}, int64(limit) + 1, nil
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (*fakeReceiptMailer) Available() bool { return true }

func (m *fakeReceiptMailer) SendRaw(_ context.Context, to, subject, html string) error {
	m.sent = append(m.sent, sentEmail{to: to, subject: subject, html: html})
	return nil
}

func (m *fakeReceiptMailer) SendWithFiles(_ context.Context, message email.Message) error {
	m.sent = append(m.sent, sentEmail{to: message.To[0], subject: message.Subject, html: message.HTML, files: message.Attachments, from: message.FromName, replyTo: message.ReplyTo})
	return nil
}

func newReceiptHarness(t *testing.T, auth plugincaps.AuthorizationPort) (*returnHarness, *fakeReceiptMailer) {
	t.Helper()
	h := newReturnHarness(t, auth)
	mailer := &fakeReceiptMailer{}
	h.svc.mailer = mailer
	h.repo.Seed("Company", map[string]any{
		"id": "c1", "tenant_id": "t1", "name": "Noor", "legal_name": "Noor Trading LLC",
		"address": "12 Market Street", "city": "Cairo", "tax_id": "TAX-123", "currency": "EGP", "timezone": "Africa/Cairo",
	})
	h.repo.Seed("ReceiptTemplate", map[string]any{
		"id": "rt1", "tenant_id": "t1", "company_id": "c1", "is_default": true, "is_active": true,
		"footer_text": "No refunds after 14 days",
	})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 60.0}, map[string]any{"payment_method": "card", "amount": 50.0})
	return h, mailer
}

func receiptRows(t *testing.T, h *returnHarness) []map[string]any {
	t.Helper()
	return listRows(t, h, "Receipt", map[string]any{"sale_id": "s1"})
}

func TestSaleReceiptContextReadsAllReturnsAndPayments(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	repo := &receiptPagedRowsCRUD{CRUDPort: h.svc.Repo()}
	vars, err := h.svc.saleReceiptContext(ctx, repo, sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	document := vars["document"].(map[string]any)
	if document["refunded"] != 502.0 || repo.returnCalls != 2 || len(vars["tenders"].([]any)) != 201 || repo.paymentCalls != 2 {
		t.Fatalf("refunded=%v return pages=%d tenders=%d payment pages=%d",
			document["refunded"], repo.returnCalls, len(vars["tenders"].([]any)), repo.paymentCalls)
	}
}

func TestSaleReceiptContextCountsOnlyCompletedReturns(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	for _, ret := range []map[string]any{
		{"id": "return-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "COMPLETED", "total": 3.0},
		{"id": "return-2", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "cancelled", "total": 7.0},
	} {
		h.repo.Seed("Return", ret)
	}
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := vars["document"].(map[string]any)["refunded"]; got != 3.0 {
		t.Fatalf("refunded=%v, want 3", got)
	}
}

func TestSaleReceiptContextRejectsMalformedCompletedReturn(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	h.repo.Seed("Return", map[string]any{
		"id": "return-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"status": "completed", "total": "invalid",
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{}); err == nil || vars != nil {
		t.Fatalf("malformed completed return produced receipt context: %+v, err %v", vars, err)
	}
}

func TestSaleReceiptContextExcludesPendingPayment(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	h.repo.Seed("Payment", map[string]any{
		"id": "pending", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale",
		"reference_id": "s1", "payment_type": "sale_payment", "status": "pending",
		"payment_method": "card", "amount": 10.0,
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(vars["tenders"].([]any)); got != 2 {
		t.Fatalf("receipt includes %d tenders, want two completed payments", got)
	}
}

// Checkout keeps the tip in the sale's payment details (raw_payload), where
// the receipt reads it: the tenders it lists include the tip.
func TestSaleReceiptContextShowsTheTip(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	if _, err := h.repo.Update(ctx, "Sale", "s1", map[string]any{
		"raw_payload": map[string]any{"payment_details": map[string]any{"tip_amount": 7.5}},
	}); err != nil {
		t.Fatal(err)
	}
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	if got := vars["document"].(map[string]any)["tip"]; got != 7.5 {
		t.Fatalf("tip = %v, want 7.5", got)
	}
}

func TestGetSaleReceipt_WeighedGoodsSayTheirUnit(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["items"] = []any{
		map[string]any{"product_id": "p1", "product_name": "Cumin", "quantity": 0.25, "unit_price": 300, "line_total": 75, "unit_of_measure": "kg"},
		map[string]any{"product_id": "p2", "product_name": "Tea box", "quantity": 2, "unit_price": 50, "line_total": 100, "unit_of_measure": "pcs"},
	}
	for language, want := range map[string][]string{
		"en": {"0.25 kg x 300.00 EGP/kg", "2 x 50.00 EGP<"},
		"ar": {`0.25 كجم x <span dir="ltr">300.00</span> ج.م./كجم`, `2 x <span dir="ltr">50.00</span> ج.م.<`},
	} {
		html, err := h.svc.renderSaleReceipt(ctx, h.svc.Repo(), sale, issuedReceipt{language: language})
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range want {
			if !strings.Contains(html, line) {
				t.Errorf("%s receipt lacks %q", language, line)
			}
		}
	}
}

func TestGetSaleReceipt_NamesTheSerialNumbersSold(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["items"] = []any{map[string]any{
		"product_id": "p1", "product_name": "Phone", "quantity": 2, "unit_price": 50, "line_total": 100,
		"notes": "Blue case", "serial_numbers": []any{"SN-1", "SN-2"},
	}}
	for language, want := range map[string]string{
		"en": "Blue case · Serial no. SN-1, SN-2",
		"ar": "Blue case · الرقم التسلسلي SN-1, SN-2",
	} {
		html, err := h.svc.renderSaleReceipt(ctx, h.svc.Repo(), sale, issuedReceipt{language: language})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, want) {
			t.Errorf("%s receipt lacks %q", language, want)
		}
	}
}

func TestGetSaleReceipt_SellerDetailsAndNothingIssued(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	res, err := h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Noor Trading LLC", "12 Market Street", "Tax ID: TAX-123", "Tax invoice", "INV-1", "No refunds after 14 days", "Card"} {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("receipt lacks %q", want)
		}
	}
	if strings.Contains(res.HTML, "COPY") {
		t.Error("a receipt viewed on screen is marked as a copy")
	}
	if rows := receiptRows(t, h); len(rows) != 0 {
		t.Fatalf("a preview issued %d receipts", len(rows))
	}
}

func TestSaleReceipt_ImportedSaleNumberAcrossChannels(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["invoice_number"], sale["sale_number"] = "  ", " INV-LEGACY-1 "
	h.repo.Seed("Sale", sale)

	preview, err := h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil || preview.InvoiceNumber != "INV-LEGACY-1" || !strings.Contains(preview.HTML, "INV-LEGACY-1") {
		t.Fatalf("imported preview: %+v, %v", preview, err)
	}
	if rows := receiptRows(t, h); len(rows) != 0 {
		t.Fatalf("preview issued %d receipts", len(rows))
	}
	printed, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil || printed.InvoiceNumber != preview.InvoiceNumber || !strings.Contains(printed.HTML, preview.InvoiceNumber) {
		t.Fatalf("imported print: %+v, %v", printed, err)
	}
	if _, err := h.svc.EmailSaleReceipt(ctx, EmailSaleReceiptRequest{SaleID: "s1", To: "customer@example.test"}); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 1 || mailer.sent[0].subject != "Receipt INV-LEGACY-1" || !strings.Contains(mailer.sent[0].html, preview.InvoiceNumber) {
		t.Fatalf("imported email: %+v", mailer.sent)
	}
	rows := receiptRows(t, h)
	if len(rows) != 2 {
		t.Fatalf("want print and email receipts, got %d", len(rows))
	}
	for _, row := range rows {
		if row["receipt_number"] != preview.InvoiceNumber {
			t.Fatalf("persisted receipt number: %v", row)
		}
	}
}

func TestSaleReceipt_ProductIdentitySnapshotAndLegacyFallback(t *testing.T) {
	for _, tc := range []struct {
		name, snapshot, productCompany, want string
	}{
		{"legacy line", "", "c1", "عصير تمر هندى الشنوانى"},
		{"saved sale snapshot", "Original juice name", "c1", "Original juice name"},
		{"another company", "", "other-company", "Product unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newReceiptHarness(t, permissiveAuthPort{})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
			h.repo.Seed("Product", map[string]any{"id": "juice", "tenant_id": "t1", "company_id": tc.productCompany, "name": "عصير تمر هندى الشنوانى"})
			sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
			sale["items"] = []any{map[string]any{"product_id": "juice", "product_name": tc.snapshot, "quantity": 1, "unit_price": 5, "line_total": 5}}
			h.repo.Seed("Sale", sale)
			res, err := h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(res.HTML, tc.want) {
				t.Fatalf("receipt does not contain %q", tc.want)
			}
			if tc.productCompany != "c1" && strings.Contains(res.HTML, "عصير تمر هندى الشنوانى") {
				t.Fatal("receipt exposed another company's product")
			}
		})
	}
}

type productCountingReceiptCRUD struct {
	plugincaps.CRUDPort
	productLists int
	productGets  int
}

func (c *productCountingReceiptCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Product" {
		c.productLists++
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (c *productCountingReceiptCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "Product" {
		c.productGets++
	}
	return c.CRUDPort.Get(ctx, entity, id)
}

func TestSaleReceipt_BatchesLegacyProductLookups(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
	h.repo.Seed("Product",
		map[string]any{"id": "p-live", "tenant_id": "t1", "company_id": "c1", "name": "Live Coffee"},
		map[string]any{"id": "p-arch", "tenant_id": "t1", "company_id": "c1", "name": "Archived Tea", "archived": true},
		map[string]any{"id": "p-other", "tenant_id": "t1", "company_id": "c2", "name": "Other Co Secret"},
	)
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["items"] = []any{
		map[string]any{"product_id": "p-live", "quantity": 1, "unit_price": 10, "line_total": 10},
		map[string]any{"product_id": "p-live", "quantity": 2, "unit_price": 10, "line_total": 20},
		map[string]any{"product_id": "p-arch", "quantity": 1, "unit_price": 15, "line_total": 15},
		map[string]any{"product_id": "p-other", "quantity": 1, "unit_price": 20, "line_total": 20},
		map[string]any{"product_id": "p-snap", "product_name": "Snapshot Pastry", "quantity": 1, "unit_price": 5, "line_total": 5},
	}
	h.repo.Seed("Sale", sale)

	counting := &productCountingReceiptCRUD{CRUDPort: h.svc.Repo()}
	vars, err := h.svc.saleReceiptContext(ctx, counting, sale, issuedReceipt{})
	if err != nil {
		t.Fatalf("saleReceiptContext: %v", err)
	}
	if counting.productGets != 0 || counting.productLists != 1 {
		t.Fatalf("expected 0 Product Get calls and 1 batched List call, got gets=%d lists=%d",
			counting.productGets, counting.productLists)
	}
	lines := vars["lines"].([]any)
	wantNames := []string{"Live Coffee", "Live Coffee", "Archived Tea", "Product unavailable", "Snapshot Pastry"}
	if len(lines) != len(wantNames) {
		t.Fatalf("expected %d lines, got %d", len(wantNames), len(lines))
	}
	for i, want := range wantNames {
		if got := lines[i].(map[string]any)["name"]; got != want {
			t.Fatalf("line %d name = %q, want %q", i, got, want)
		}
	}
}

// The items snapshot holds the net line; the receipt lists the gross line so
// the lines add up to the subtotal the discount row is taken from.
func TestSaleReceiptContextListsGrossLines(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["items"] = []any{map[string]any{"product_name": "Mug", "quantity": 2, "unit_price": 40, "discount_total": 20, "line_total": 80, "notes": " Gift wrap "}}
	h.repo.Seed("Sale", sale)
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	line := vars["lines"].([]any)[0].(map[string]any)
	if line["amount"] != 100.0 || line["unit_price"] != 50.0 || line["note"] != "Gift wrap" {
		t.Fatalf("receipt line = %v, want gross 2 x 50 = 100 with its note", line)
	}
}

// With tax-inclusive prices the snapshot's line total is also net of its tax:
// the receipt line is the shelf price again, so the lines add up to the
// subtotal (100, less 10 discount = 90 total, 11.05 tax inside it).
func TestSaleReceiptContextListsGrossLinesAtTaxInclusivePrices(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["subtotal"], sale["discount"], sale["tax"], sale["total"] = 100.0, 10.0, 11.05, 90.0
	sale["items"] = []any{map[string]any{"product_name": "Mug", "quantity": 1, "unit_price": 78.95, "discount_total": 10, "tax_total": 11.05, "line_total": 78.95}}
	h.repo.Seed("Sale", sale)
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	line := vars["lines"].([]any)[0].(map[string]any)
	if math.Abs(line["amount"].(float64)-100) > 1e-9 || math.Abs(line["unit_price"].(float64)-100) > 1e-9 {
		t.Fatalf("receipt line = %v, want the shelf price 100", line)
	}
	// Tax-exclusive: the line is net + discount (the tax is added below the subtotal).
	if saleRowPricesIncludeTax(map[string]any{"subtotal": 100.0, "discount": 10.0, "tax": 12.6, "total": 102.6}) {
		t.Fatal("a tax-exclusive sale read as tax-inclusive")
	}
}

func TestSaleDocumentNumber_PrefersInvoiceNumber(t *testing.T) {
	if got := saleDocumentNumber(map[string]any{"invoice_number": " INV-1 ", "sale_number": "SALE-1"}); got != "INV-1" {
		t.Fatalf("got %q", got)
	}
}

func TestPrintSaleReceipt_OriginalThenNumberedCopies(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "sup-1", "supervisor")

	res, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ReceiptType != receiptOriginal || res.CopyNumber != 0 || strings.Contains(res.HTML, "COPY") {
		t.Fatalf("first print should be the unmarked original: %s #%d", res.ReceiptType, res.CopyNumber)
	}
	for want := 1; want <= 2; want++ {
		res, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
		if err != nil {
			t.Fatal(err)
		}
		if res.ReceiptType != receiptCopy || res.CopyNumber != want {
			t.Fatalf("reprint %d: got %s #%d", want, res.ReceiptType, res.CopyNumber)
		}
		if !strings.Contains(res.HTML, "COPY "+string(rune('0'+want))) {
			t.Fatalf("reprint %d is not marked as copy %d", want, want)
		}
	}
	rows := receiptRows(t, h)
	if len(rows) != 3 {
		t.Fatalf("want 3 receipts, got %d", len(rows))
	}
	copies := 0
	for _, r := range rows {
		if r["format"] != receiptFormatPrint {
			t.Fatalf("unexpected receipt row %v", r)
		}
		if r["receipt_type"] == receiptCopy {
			copies++
			if r["reprint_authorized_by"] != "sup-1" {
				t.Fatalf("copy without its authoriser: %v", r)
			}
		}
	}
	if copies != 2 {
		t.Fatalf("want 2 copies, got %d", copies)
	}
}

// The cashier's till prints the original at checkout and may reprint a
// numbered, marked copy (pos:access); a caller without till access may not.
func TestPrintSaleReceipt_CashierMayReprintACopy(t *testing.T) {
	h, _ := newReceiptHarness(t, cashierReceiptAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")

	res, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil || res.ReceiptType != receiptOriginal {
		t.Fatalf("checkout print: %+v, %v", res, err)
	}
	res, err = h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil || res.ReceiptType != receiptCopy || res.CopyNumber != 1 || !strings.Contains(res.HTML, "COPY 1") {
		t.Fatalf("cashier reprint: %+v, %v", res, err)
	}
	if rows := receiptRows(t, h); len(rows) != 2 {
		t.Fatalf("want original and copy recorded, got %d rows", len(rows))
	}
}

func TestPrintSaleReceipt_ReprintNeedsTillAccess(t *testing.T) {
	h, _ := newReceiptHarness(t, noTillAccessAuth{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "viewer-1", "viewer")

	if res, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"}); err != nil || res.ReceiptType != receiptOriginal {
		t.Fatalf("first print: %+v, %v", res, err)
	}
	if _, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"}); !apperr.IsForbidden(err) {
		t.Fatalf("want forbidden reprint, got %v", err)
	}
	if rows := receiptRows(t, h); len(rows) != 1 {
		t.Fatalf("a refused reprint issued a receipt: %d rows", len(rows))
	}
}

func TestEmailSaleReceipt_FirstIsOriginalThenCopies(t *testing.T) {
	h, mailer := newReceiptHarness(t, cashierReceiptAuth{})
	cashier := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")

	res, err := h.svc.EmailSaleReceipt(cashier, EmailSaleReceiptRequest{SaleID: "s1", To: " Customer <buyer@example.com> "})
	if err != nil {
		t.Fatal(err)
	}
	if res.ReceiptType != receiptOriginal || res.To != "buyer@example.com" {
		t.Fatalf("first email: %+v", res)
	}
	if len(mailer.sent) != 1 || strings.Contains(mailer.sent[0].html, "COPY") || !strings.Contains(mailer.sent[0].html, "<html>") {
		t.Fatalf("first email should be the original receipt as HTML: %+v", mailer.sent)
	}

	if _, err := h.svc.EmailSaleReceipt(cashier, EmailSaleReceiptRequest{SaleID: "s1", To: "buyer@example.com"}); !apperr.IsForbidden(err) {
		t.Fatalf("a cashier re-sent a receipt: %v", err)
	}

	h.svc.auth = permissiveAuthPort{}
	supervisor := testutil.ScopedContext(t, "t1", "c1", "sup-1", "supervisor")
	res, err = h.svc.EmailSaleReceipt(supervisor, EmailSaleReceiptRequest{SaleID: "s1", To: "buyer@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ReceiptType != receiptCopy || res.CopyNumber != 1 || !strings.Contains(mailer.sent[1].html, "COPY 1") {
		t.Fatalf("re-email: %+v", res)
	}
	if rows := receiptRows(t, h); len(rows) != 2 {
		t.Fatalf("want 2 receipts, got %d", len(rows))
	}
}

func TestEmailSaleReceipt_Refusals(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	for _, to := range []string{"", "not-an-address", "a@example.com\r\nBcc: b@example.com"} {
		if _, err := h.svc.EmailSaleReceipt(ctx, EmailSaleReceiptRequest{SaleID: "s1", To: to}); apperr.HTTPStatus(err) != 400 && apperr.HTTPStatus(err) != 422 {
			t.Errorf("to %q: want a validation error, got %v", to, err)
		}
	}
	other := testutil.ScopedContext(t, "t1", "c2", "u1", "manager")
	if _, err := h.svc.EmailSaleReceipt(other, EmailSaleReceiptRequest{SaleID: "s1", To: "a@example.com"}); !apperr.IsNotFound(err) {
		t.Fatalf("another company's sale: want not found, got %v", err)
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("refused requests sent %d emails", len(mailer.sent))
	}
}

// The cash line shows what the customer handed over (settled + change), and a
// variant line prints the till's full variant name once, not after the
// product's name again.
func TestSaleReceiptContextCashTenderedAndVariantName(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["change_given"] = 40.0
	sale["items"] = []any{
		map[string]any{"product_name": "T-shirt", "variant_name": "T-shirt - M / Black", "quantity": 1, "unit_price": 60, "line_total": 60},
		map[string]any{"product_name": "Mug", "variant_name": "Blue", "quantity": 1, "unit_price": 50, "line_total": 50},
	}
	h.repo.Seed("Sale", sale)
	vars, err := h.svc.saleReceiptContext(ctx, h.svc.Repo(), sale, issuedReceipt{})
	if err != nil {
		t.Fatal(err)
	}
	lines := vars["lines"].([]any)
	if got := lines[0].(map[string]any)["name"]; got != "T-shirt - M / Black" {
		t.Fatalf("variant line name = %q", got)
	}
	if got := lines[1].(map[string]any)["name"]; got != "Mug · Blue" {
		t.Fatalf("short variant line name = %q", got)
	}
	amounts := map[string]float64{}
	for _, tender := range vars["tenders"].([]any) {
		m := tender.(map[string]any)
		amounts[m["method"].(string)] = m["amount"].(float64)
	}
	if amounts["Cash"] != 100 || amounts["Card"] != 50 {
		t.Fatalf("tenders = %v, want cash tendered 100 (60 + 40 change) and card 50", amounts)
	}
}

// Tax-inclusive prices: the tax is inside the total, so it prints under the
// total as "Includes tax" and the rows add up (100 less 10 = 90), instead of
// "Subtotal 100 / Tax 11.05 / Total 90".
func TestGetSaleReceipt_TaxInclusiveTotalsAddUp(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "cashier")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["subtotal"], sale["discount"], sale["tax"], sale["total"], sale["currency"] = 100.0, 10.0, 11.05, 90.0, "EGP"
	sale["items"] = []any{map[string]any{"product_name": "Mug", "quantity": 1, "unit_price": 78.95, "discount_total": 10, "tax_total": 11.05, "line_total": 78.95}}
	h.repo.Seed("Sale", sale)

	res, err := h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	total := strings.Index(res.HTML, "<span>Total</span><span>90.00 EGP</span>")
	included := strings.Index(res.HTML, "<span>Includes tax</span><span>11.05 EGP</span>")
	if total < 0 || included < total {
		t.Fatalf("tax-inclusive receipt must print the total, then the tax inside it:\n%s", res.HTML)
	}
	for _, want := range []string{"<span>Subtotal</span><span>100.00 EGP</span>", "<span>Discount</span><span>-10.00 EGP</span>"} {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("receipt lacks %q", want)
		}
	}
	if strings.Contains(res.HTML, "<span>Tax</span>") {
		t.Error("a tax-inclusive receipt lists the tax as a row to add")
	}

	// Without a discount the subtotal would only repeat the total.
	sale["subtotal"], sale["discount"], sale["tax"], sale["total"] = 95.0, 0.0, 11.67, 95.0
	h.repo.Seed("Sale", sale)
	res, err = h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.HTML, "<span>Subtotal</span>") || !strings.Contains(res.HTML, "<span>Includes tax</span><span>11.67 EGP</span>") {
		t.Fatalf("undiscounted tax-inclusive receipt:\n%s", res.HTML)
	}

	// Prices before tax keep subtotal + tax = total.
	sale["subtotal"], sale["discount"], sale["tax"], sale["total"] = 100.0, 10.0, 12.6, 102.6
	h.repo.Seed("Sale", sale)
	res, err = h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.HTML, "<span>Tax</span><span>12.60 EGP</span>") || strings.Contains(res.HTML, "Includes tax") {
		t.Fatalf("tax-exclusive receipt:\n%s", res.HTML)
	}
}

// An Arabic till prints the receipt in Arabic, right to left, with each
// figure kept left-to-right beside the currency's Arabic name; the email's
// subject follows.
func TestSaleReceipt_ArabicIsRightToLeft(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["subtotal"], sale["discount"], sale["tax"], sale["total"], sale["currency"] = 100.0, 10.0, 11.05, 90.0, "EGP"
	h.repo.Seed("Sale", sale)

	res, err := h.svc.PrintSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1", Language: "ar-EG"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<html lang="ar" dir="rtl">`, `class="rtl `, "فاتورة ضريبية", "الرقم الضريبي: TAX-123",
		`<span>الإجمالي</span><span><span dir="ltr">90.00</span> ج.م.</span>`,
		`<span>الخصم</span><span><span dir="ltr">-10.00</span> ج.م.</span>`,
		`<span>شامل الضريبة</span><span><span dir="ltr">11.05</span> ج.م.</span>`,
		"بطاقة",
	} {
		if !strings.Contains(res.HTML, want) {
			t.Errorf("Arabic receipt lacks %q", want)
		}
	}
	for _, english := range []string{"Subtotal", "Total", "Tax ID", "Invoice<", "Cashier", "Card", "Thank you"} {
		if strings.Contains(res.HTML, english) {
			t.Errorf("Arabic receipt still prints %q", english)
		}
	}
	if _, err := h.svc.EmailSaleReceipt(ctx, EmailSaleReceiptRequest{SaleID: "s1", To: "customer@example.test", Language: "ar"}); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 1 || mailer.sent[0].subject != "إيصال INV-1" {
		t.Fatalf("Arabic receipt email: %+v", mailer.sent)
	}
	// No language asked for: English, left to right.
	res, err = h.svc.GetSaleReceipt(ctx, SaleReceiptRequest{SaleID: "s1"})
	if err != nil || !strings.Contains(res.HTML, "<html>") || strings.Contains(res.HTML, `dir="rtl"`) {
		t.Fatalf("default receipt is not English left-to-right: %v\n%s", err, res.HTML)
	}
}

func TestGetSaleReceipt_TableServiceOrder(t *testing.T) {
	h, _ := newReceiptHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	sale["order_type"] = "takeaway"
	sale["items"] = []any{
		map[string]any{"product_id": "p1", "product_name": "Plate", "quantity": 1, "unit_price": 50, "line_total": 50},
		map[string]any{"product_id": "p2", "product_name": "Service charge 12.5%", "quantity": 1, "unit_price": 6.25, "line_total": 6.25, "is_service_charge": true},
	}
	for language, want := range map[string][]string{
		"en": {"<span>Order</span><span>Takeaway</span>", "<span>Service charge 12.5%</span>"},
		"ar": {"<span>نوع الطلب</span><span>سفري</span>", "<span>رسوم الخدمة 12.5%</span>"},
	} {
		html, err := h.svc.renderSaleReceipt(ctx, h.svc.Repo(), sale, issuedReceipt{language: language})
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range want {
			if !strings.Contains(html, line) {
				t.Errorf("%s receipt lacks %q", language, line)
			}
		}
	}
}
