package service

import (
	"context"
	"strings"
	"testing"
)

func TestRenderPurchaseOrderEmail(t *testing.T) {
	po := map[string]any{
		"order_number": "PO-000001", "currency": "EGP", "issued_at": "2026-10-10",
		"payment_terms": "net_30", "subtotal": 476.0, "tax_total": 0.0, "total": 476.0,
	}
	items := []map[string]any{
		{"description": "Potato chips", "quantity": 40.0, "unit_price": 6.5, "line_total": 260.0, "created_at": "2026-10-10T06:02:00Z"},
		{"description": "Cola <330ml>", "quantity": 24.0, "unit_price": 9.0, "line_total": 216.0, "created_at": "2026-10-10T06:01:00Z"},
	}
	po["discount_total"] = 10.0
	html, number, err := renderPurchaseOrderEmail(po, items, "Nile Traders", "Cairo Beverages")
	if err != nil {
		t.Fatal(err)
	}
	if number != "PO-000001" {
		t.Fatalf("number = %q", number)
	}
	for _, want := range []string{"Net 30", "EGP 476.00", "-EGP 10.00", "EGP 6.50", "10 Oct 2026", "Cola &lt;330ml&gt;"} {
		if !strings.Contains(html, want) {
			t.Fatalf("email lacks %q", want)
		}
	}
	if strings.Index(html, "Cola") > strings.Index(html, "Potato") {
		t.Fatal("lines are not in entry order")
	}
}

func TestRenderPurchaseOrderEmailCurrencyDecimals(t *testing.T) {
	po := map[string]any{
		"order_number": "PO-000002", "currency": "KWD", "created_at": "2026-10-11T08:00:00Z",
		"subtotal": 12.25, "tax_total": 0.0, "total": 12.25,
	}
	items := []map[string]any{{"description": "Ink", "quantity": 2.0, "unit_price": 6.1255, "line_total": 12.251}}
	html, _, err := renderPurchaseOrderEmail(po, items, "Nile Traders", "Gulf Inks")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"KWD 12.250", "KWD 6.1255", "KWD 12.251", "11 Oct 2026"} {
		if !strings.Contains(html, want) {
			t.Fatalf("email lacks %q", want)
		}
	}
	if strings.Contains(html, "Discount") {
		t.Fatal("an order without a discount shows a discount row")
	}
}

type countingMailer struct{ sent []string }

func (m *countingMailer) Available() bool { return true }
func (m *countingMailer) SendRaw(_ context.Context, to, _, _ string) error {
	m.sent = append(m.sent, to)
	return nil
}

// Two requests to mail an approved order (two people at once, or a double
// click) send one mail: the second finds the order just sent to that address.
// Another address is another mail.
func TestEmailPurchaseOrder_RepeatWithinAMinuteSendsOnce(t *testing.T) {
	f := newPurchasingFixture(t, "approved")
	f.repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active", "email": "orders@acme.test"})
	mailer := &countingMailer{}
	f.domain.mailer = mailer
	for i := 0; i < 2; i++ {
		out, err := f.domain.EmailPurchaseOrder(adminCtx(), EmailPurchaseOrderRequest{PurchaseOrderID: "po-1"})
		if err != nil {
			t.Fatal(err)
		}
		if out.Status != "sent" || out.To != "orders@acme.test" {
			t.Fatalf("attempt %d: %+v", i+1, out)
		}
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("mails sent = %v, want one", mailer.sent)
	}
	if f.status(t) != "sent" {
		t.Fatalf("status = %s, want sent", f.status(t))
	}
	if _, err := f.domain.EmailPurchaseOrder(adminCtx(), EmailPurchaseOrderRequest{PurchaseOrderID: "po-1", To: "buyer@acme.test"}); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 2 || mailer.sent[1] != "buyer@acme.test" {
		t.Fatalf("mails sent = %v, want a second one to the other address", mailer.sent)
	}
}

// Each line reads quantity x unit cost less its discount, and prices that
// include tax say so: the lines less the discount are the total.
func TestRenderPurchaseOrderEmailAddsUp(t *testing.T) {
	po := map[string]any{
		"order_number": "PO-2", "currency": "EGP", "issued_at": "2026-10-10",
		"discount_total": 10.0, "subtotal": 175.0, "tax_total": 25.0, "total": 200.0,
	}
	items := []map[string]any{
		{"description": "Chips", "quantity": 10.0, "unit_price": 12.0, "discount_amount": 20.0, "line_total": 120.0},
		{"description": "Cola", "quantity": 10.0, "unit_price": 11.0, "line_total": 110.0},
	}
	html, _, err := renderPurchaseOrderEmail(po, items, "Nile Traders", "Cairo Beverages")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"EGP 100.00<br>", "after EGP 20.00 off", "Subtotal before tax", "Tax included", "EGP 200.00"} {
		if !strings.Contains(html, want) {
			t.Fatalf("email lacks %q:\n%s", want, html)
		}
	}
	po["subtotal"], po["total"] = 200.0, 225.0
	html, _, _ = renderPurchaseOrderEmail(po, items, "Nile Traders", "Cairo Beverages")
	if strings.Contains(html, "Tax included") || strings.Contains(html, "before tax") {
		t.Fatal("tax added on top was labelled as included")
	}
}
