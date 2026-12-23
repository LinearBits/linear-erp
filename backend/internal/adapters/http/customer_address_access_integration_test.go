//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	ticketsservice "github.com/LinearBits/linear-erp/internal/modules/tickets/service"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/visitmail"
)

// asRole is ctx as somebody who holds a role of the workspace's own.
func (w *commsWorld) asRole(roleID string) context.Context {
	return tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: "it-colleague", Role: "employee", RoleID: roleID})
}

// answers is what a call told, as the browser gets it.
func answers(t *testing.T, value any, err error) string {
	t.Helper()
	require.NoError(t, err)
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return string(raw)
}

// A role that hides the customer's address is not told it by the pages that say
// where a mail went.
func TestAHiddenCustomerAddressIsNotNamedByItsMails(t *testing.T) {
	const address = "mona@example.com"
	w := bookingsWorld(t, true)
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ('hidden-' || $1, $1::uuid, $2, 'Mona', $3)`, w.tenantID, w.companyID, address)
	customer := "hidden-" + w.tenantID
	visit := w.appointment(map[string]any{"customer_id": customer, "invitee_email": "", "appointment_start": w.inDays(3, 10).Format(time.RFC3339)})
	w.deliver()
	require.NotEmpty(t, w.mailed(address))
	w.exec(`INSERT INTO tickets (id, tenant_id, company_id, subject, status, ticket_origin, customer_id) VALUES ('ticket-' || $1, $1::uuid, $2, 'Late', 'open', 'erp', $3)`, w.tenantID, w.companyID, customer)

	seen := func(role string) map[string]string {
		ctx := w.asRole(role)
		messages, err := bookingsservice.CustomerMail(w.deps, nil).MessagesOf(ctx, visitmail.OfRecord{ID: visit})
		out := map[string]string{"messages": answers(t, messages, err)}
		target, err := ticketsservice.New(w.deps).TicketReplyTarget(ctx, "ticket-"+w.tenantID)
		out["reply"] = answers(t, target, err)
		return out
	}
	grants := []string{"customer:view", "appointment:view", "ticket:view", "ticketcomment:create"}
	for name, told := range seen(seedCustomRole(w.ctx, t, w.db, w.tenantID, `{"customer":{"email":false}}`, grants...)) {
		if strings.Contains(told, address) {
			t.Errorf("%s names the address: %s", name, told)
		}
	}
	for name, told := range seen(seedCustomRole(w.ctx, t, w.db, w.tenantID, `{"appointment":{"invitee_email":false}}`, grants...)) {
		if !strings.Contains(told, address) {
			t.Errorf("%s keeps the address from a role that sees it: %s", name, told)
		}
	}
}

func TestAHiddenCustomerAddressIsNotNamedByAnInvoice(t *testing.T) {
	f := newPDFFlow(t)
	customer := f.customer("boss")
	f.exec(`UPDATE customers SET email = 'mona@example.com' WHERE id = $1`, customer)
	invoice := f.invoice("sales", "sent", customer)
	role := seedCustomRole(f.ctx, t, f.owner, f.tenantID, `{"customer":{"email":false}}`, "invoice:view", "invoice:edit", "customer:view")
	clerk := f.scope("clerk", "employee")
	clerk.RoleID = role

	code, sent := f.call(clerk, "emailSalesDocument", map[string]any{"document": "invoice", "id": invoice})
	require.Equal(t, http.StatusOK, code, sent)
	require.Len(t, f.mail.all(), 1)
	require.Equal(t, []string{"mona@example.com"}, f.mail.all()[0].To)
	code, state := f.call(clerk, "getInvoiceEmail", map[string]any{"invoice_id": invoice})
	require.Equal(t, http.StatusOK, code, state)
	for name, told := range map[string]map[string]any{"emailSalesDocument": sent, "getInvoiceEmail": state} {
		if strings.Contains(answers(t, told, nil), "mona@example.com") {
			t.Errorf("%s names the address: %v", name, told)
		}
	}
	require.Equal(t, "mona@example.com", f.emailOf(invoice)["sent_to"])
}

// The supplier's address is not named by the answer to emailing an order either,
// unless the person typed it.
func TestAHiddenSupplierAddressIsNotNamedByAnOrder(t *testing.T) {
	const address = "orders@acme.example"
	f := newPDFFlow(t)
	grants := []string{"purchaseorder:view", "purchaseorder:edit", "vendor:view"}
	for hidden, names := range map[string]bool{`{"vendor":{"email":false}}`: false, `{"vendor":{"phone":false}}`: true} {
		order := f.order()
		f.exec(`UPDATE purchase_orders SET order_number = left(id, 8) WHERE id = $1`, order)
		f.exec(`UPDATE vendors SET email = $2 WHERE tenant_id = $1`, f.tenantID, address)
		buyer := f.scope("buyer", "employee")
		buyer.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, hidden, grants...)
		before := len(f.mail.all())
		code, sent := f.call(buyer, "emailPurchaseOrder", map[string]any{"purchase_order_id": order})
		require.Equal(t, http.StatusOK, code, sent)
		require.Len(t, f.mail.all(), before+1)
		require.Equal(t, []string{address}, f.mail.all()[before].To)
		require.Equal(t, names, strings.Contains(answers(t, sent, nil), address), "%s: %v", hidden, sent)
	}
}

// A document's PDF prints who it is for: a role that hides one of those details
// does not read it there.
func TestADocumentDoesNotPrintAHiddenDetailOfItsParty(t *testing.T) {
	f := newPDFFlow(t)
	customer, order := f.customer("boss"), f.order()
	f.exec(`UPDATE vendors SET tax_id = '4711' WHERE tenant_id = $1`, f.tenantID)
	invoice := f.invoice("sales", "sent", customer)
	grants := []string{"invoice:view", "customer:view", "purchaseorder:view", "vendor:view"}
	for hidden, wants := range map[string]map[string]int{
		`{"customer":{"email":false}}`:        {"invoice": http.StatusForbidden, "statement": http.StatusOK, "order": http.StatusOK},
		`{"vendor":{"tax_id":false}}`:         {"invoice": http.StatusOK, "statement": http.StatusOK, "order": http.StatusForbidden},
		`{"customer":{"credit_limit":false}}`: {"invoice": http.StatusOK, "statement": http.StatusOK, "order": http.StatusOK},
	} {
		clerk := f.scope("clerk", "employee")
		clerk.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, hidden, grants...)
		for what, ask := range map[string]struct {
			fn      string
			payload map[string]any
		}{
			"invoice":   {"getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice}},
			"statement": {"getSalesDocumentPdf", map[string]any{"document": "statement", "id": customer, "period_from": "2026-01-01", "period_to": "2026-12-31"}},
			"order":     {"getPurchaseOrderPdf", map[string]any{"purchase_order_id": order}},
		} {
			if code, out := f.call(clerk, ask.fn, ask.payload); code != wants[what] {
				t.Errorf("%s with %s: %d %v, want %d", what, hidden, code, out["body"], wants[what])
			}
		}
	}
}

// What a role may not download it does not have emailed to itself either.
func TestAHiddenDetailIsNotEmailedToAnAddressOfTheReadersOwn(t *testing.T) {
	f := newPDFFlow(t)
	customer := f.customer("boss")
	invoice, statement := f.invoice("sales", "sent", customer), map[string]any{"document": "statement", "id": customer, "period_from": "2026-01-01", "period_to": "2026-12-31"}
	clerk := f.scope("clerk", "employee")
	clerk.RoleID = seedCustomRole(f.ctx, t, f.owner, f.tenantID, `{"customer":{"email":false,"tax_id":false}}`, "invoice:view", "invoice:edit", "customer:view")

	code, out := f.call(clerk, "emailSalesDocument", map[string]any{"document": "invoice", "id": invoice, "to": "clerk@home.example"})
	require.Equal(t, http.StatusForbidden, code, out)
	require.Empty(t, f.mail.all())

	code, out = f.call(clerk, "getCustomerStatement", map[string]any{"customer_id": customer, "from": "2026-01-01", "to": "2026-12-31"})
	require.Equal(t, http.StatusOK, code, out)
	told := answers(t, out, nil)
	statement["to"] = "clerk@home.example"
	code, out = f.call(clerk, "emailSalesDocument", statement)
	require.Equal(t, http.StatusOK, code, out)
	require.Len(t, f.mail.all(), 1)
	for what, text := range map[string]string{"the statement": told, "its email": f.mail.all()[0].HTML} {
		for _, hidden := range []string{"ada@example.test", "Tax ID: 77"} {
			if strings.Contains(text, hidden) {
				t.Errorf("%s shows %q", what, hidden)
			}
		}
	}
	delete(statement, "to")
	code, out = f.call(clerk, "emailSalesDocument", statement)
	require.Equal(t, http.StatusOK, code, out)
	require.Contains(t, f.mail.all()[1].HTML, "Tax ID: 77", "the customer reads their whole statement")
}
