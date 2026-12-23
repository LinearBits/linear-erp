package service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// viewOnlyDocumentAuth may read documents but not act on them.
type viewOnlyDocumentAuth struct{ permissiveAuthPort }

func (viewOnlyDocumentAuth) CheckPermission(_ context.Context, _, action string) error {
	if action == "edit" {
		return apperr.Forbidden("read-only")
	}
	return nil
}

func seedEmailDocuments(h *returnHarness) {
	h.repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "email": "ada@example.com", "tax_id": "123-456-789"})
	h.repo.Seed("Customer", map[string]any{"id": "cust-2", "tenant_id": "t1", "company_id": "c1", "full_name": "No Mail"})
	items := []any{map[string]any{"product_id": "p1", "product_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "discount": 10.0, "subtotal": 90.0, "tax_amount": 12.6}}
	h.repo.Seed("Quotation", map[string]any{
		"id": "q1", "tenant_id": "t1", "company_id": "c1", "quotation_number": "QT-1", "status": "draft",
		"customer_id": "cust-1", "customer_name": "Ada", "items": items,
		"subtotal": 90.0, "tax_amount": 12.6, "total": 102.6, "currency": "EGP",
	})
	h.repo.Seed("Quotation", map[string]any{
		"id": "q2", "tenant_id": "t1", "company_id": "c1", "quotation_number": "QT-2", "status": "draft",
		"customer_id": "cust-2", "items": items, "subtotal": 90.0, "total": 102.6,
	})
	h.repo.Seed("Invoice", map[string]any{
		"id": "i1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "", "status": "draft",
		"invoice_type": "sales", "customer_id": "cust-1", "items": items, "total": 102.6,
	})
	h.repo.Seed("Invoice", map[string]any{
		"id": "i2", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-2", "status": "partially_paid",
		"invoice_type": "sales", "customer_id": "cust-1", "items": items,
		"subtotal": 90.0, "tax": 12.6, "total": 102.6, "amount_paid": 2.6, "balance_due": 100.0, "currency": "EGP",
	})
}

// wantPDF checks that the email carries the document as one PDF named after it.
func wantPDF(t *testing.T, mail sentEmail, number string) {
	t.Helper()
	if len(mail.files) != 1 {
		t.Fatalf("%d files on the email, want the PDF", len(mail.files))
	}
	file := mail.files[0]
	if file.ContentType != "application/pdf" || !strings.Contains(file.Filename, number) ||
		!strings.HasSuffix(file.Filename, ".pdf") || !bytes.HasPrefix(file.Content, []byte("%PDF-")) {
		t.Fatalf("file on the email: %s (%s), %d bytes", file.Filename, file.ContentType, len(file.Content))
	}
}

func TestEmailSalesDocument_SendsADraftQuotation(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	res, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "ada@example.com" || res.Number != "QT-1" || res.DocumentStatus != "sent" {
		t.Fatalf("result: %+v", res)
	}
	if len(mailer.sent) != 1 || mailer.sent[0].subject != "Noor: Quotation QT-1" || mailer.sent[0].from != "Noor" || mailer.sent[0].replyTo != "shop@noor.example" {
		t.Fatalf("sent: %+v", mailer.sent)
	}
	for _, want := range []string{"Noor", "Tea", "EGP 50.00", "EGP 10.00", "EGP 90.00", "EGP 12.60", "EGP 102.60"} {
		if !strings.Contains(mailer.sent[0].html, want) {
			t.Errorf("email lacks %q", want)
		}
	}
	wantPDF(t, mailer.sent[0], "QT-1")
	rows := listRows(t, h, "Quotation", map[string]any{"id": "q1"})
	if len(rows) != 1 || rows[0]["status"] != "sent" {
		t.Fatalf("quotation should be sent: %+v", rows)
	}
}

func TestEmailSalesDocument_InvoiceShowsTheBalance(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	res, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "invoice", ID: "i2", To: "billing@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "billing@example.com" || res.DocumentStatus != "partially_paid" {
		t.Fatalf("result: %+v", res)
	}
	if html := mailer.sent[0].html; !strings.Contains(html, "Balance due") || !strings.Contains(html, "EGP 100.00") {
		t.Fatalf("invoice email lacks its balance: %s", html)
	}
	wantPDF(t, mailer.sent[0], "INV-2")
}

func TestEmailSalesDocument_Refusals(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "invoice", ID: "i1"}); !apperr.IsConflict(err) {
		t.Errorf("draft invoice: want conflict, got %v", err)
	}
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q2"}); apperr.HTTPStatus(err) != 422 && apperr.HTTPStatus(err) != 400 {
		t.Errorf("customer without email: want validation, got %v", err)
	}
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "payment", ID: "q1"}); apperr.HTTPStatus(err) != 422 && apperr.HTTPStatus(err) != 400 {
		t.Errorf("unknown document: want validation, got %v", err)
	}
	ro, roMailer := newReceiptHarness(t, viewOnlyDocumentAuth{})
	seedEmailDocuments(ro)
	if _, err := ro.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q1"}); !apperr.IsForbidden(err) {
		t.Errorf("read-only role: want forbidden, got %v", err)
	}
	if len(mailer.sent)+len(roMailer.sent) != 0 {
		t.Fatalf("refused requests sent %d emails", len(mailer.sent)+len(roMailer.sent))
	}
}

// The stored subtotal is already less the header discount: the email shows
// the lines' amount, the discount, the tax and the total, and they add up.
func TestEmailSalesDocument_HeaderDiscountAddsUp(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	h.repo.Seed("Quotation", map[string]any{
		"id": "q3", "tenant_id": "t1", "company_id": "c1", "quotation_number": "QT-3", "status": "sent",
		"customer_id": "cust-1", "customer_name": "Ada", "valid_until": "2026-11-09",
		"items":    []any{map[string]any{"product_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "subtotal": 100.0}},
		"subtotal": 80.0, "discount_amount": 20.0, "tax_amount": 11.2, "total": 91.2, "currency": "EGP",
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q3"}); err != nil {
		t.Fatal(err)
	}
	html := mailer.sent[0].html
	for _, want := range []string{"Subtotal</td><td style=\"text-align:right\">EGP 100.00", "-EGP 20.00", "EGP 91.20", "Valid until</td><td>9 Nov 2026", "Tax ID: 123-456-789"} {
		if !strings.Contains(html, want) {
			t.Errorf("email lacks %q", want)
		}
	}
}

func TestEmailSalesDocument_CarriesQuotationTermsAndTheInvoiceFooter(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	h.repo.Seed("SystemSetting", map[string]any{"id": "s-footer", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "invoice_footer", "setting_value": `"Bank: NBE 0012345"`})
	h.repo.Seed("Quotation", map[string]any{
		"id": "q3", "tenant_id": "t1", "company_id": "c1", "quotation_number": "QT-3", "status": "draft",
		"customer_id": "cust-1", "customer_name": "Ada", "subtotal": 90.0, "total": 102.6, "terms": "50% advance",
		"items": []any{map[string]any{"product_id": "p1", "product_name": "Tea", "quantity": 1.0, "unit_price": 90.0, "subtotal": 90.0}},
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q3"}); err != nil {
		t.Fatal(err)
	}
	if html := mailer.sent[0].html; !strings.Contains(html, "50% advance") || strings.Contains(html, "NBE 0012345") {
		t.Fatalf("quotation email: want its terms and no invoice footer: %s", html)
	}
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "invoice", ID: "i2", To: "billing@example.com"}); err != nil {
		t.Fatal(err)
	}
	if html := mailer.sent[1].html; !strings.Contains(html, "Bank: NBE 0012345") {
		t.Fatalf("invoice email lacks the footer: %s", html)
	}
}

// A percentage line discount reads as one, and a document in another
// currency is written in that currency's decimals.
func TestEmailSalesDocument_PercentDiscountAndDocumentCurrencyDecimals(t *testing.T) {
	h, mailer := newReceiptHarness(t, permissiveAuthPort{})
	seedEmailDocuments(h)
	h.repo.Seed("Quotation", map[string]any{
		"id": "q4", "tenant_id": "t1", "company_id": "c1", "quotation_number": "QT-4", "status": "draft",
		"customer_id": "cust-1", "customer_name": "Ada", "currency": "KWD",
		"items": []any{map[string]any{"product_name": "Tea", "quantity": 1.0, "unit_price": 14.525,
			"discount": 15.0, "discount_type": "percent", "subtotal": 12.346}},
		"subtotal": 12.346, "tax_amount": 0.0, "total": 12.346,
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "quotation", ID: "q4"}); err != nil {
		t.Fatal(err)
	}
	html := mailer.sent[0].html
	for _, want := range []string{">15%<", "KWD 14.525", "KWD 12.346"} {
		if !strings.Contains(html, want) {
			t.Errorf("email lacks %q", want)
		}
	}
	if strings.Contains(html, "KWD 15.000") {
		t.Error("the 15% discount was written as money")
	}
}

// northOnlyAuth reaches the documents of the north branch.
type northOnlyAuth struct{ permissiveAuthPort }

func (northOnlyAuth) PassesDataScope(_ context.Context, _ string, item map[string]any) bool {
	return item["warehouse_id"] == "north"
}

// The address is the caller's to choose, so emailing a document they may not
// open would be reading it.
func TestEmailSalesDocument_OnlyWhatTheCallerMayOpen(t *testing.T) {
	h, mailer := newReceiptHarness(t, northOnlyAuth{})
	seedEmailDocuments(h)
	h.repo.Seed("Invoice", map[string]any{
		"id": "i3", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-3", "status": "sent", "warehouse_id": "north",
		"invoice_type": "sales", "customer_id": "cust-1", "items": []any{}, "total": 10.0, "balance_due": 10.0, "currency": "EGP",
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "manager")

	_, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "invoice", ID: "i2", To: "me@example.com"})
	if apperr.HTTPStatus(err) != 403 || len(mailer.sent) != 0 {
		t.Fatalf("another branch's invoice: err %v, sent %+v", err, mailer.sent)
	}
	if _, err := h.svc.EmailSalesDocument(ctx, EmailSalesDocumentRequest{Document: "invoice", ID: "i3", To: "me@example.com"}); err != nil {
		t.Fatal(err)
	}
}
