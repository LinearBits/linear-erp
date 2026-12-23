//go:build integration

package http_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (a *crmApp) contacts(sc tenant.Scope, customer string) []any {
	a.t.Helper()
	code, out := a.call(sc, "listCustomerContacts", map[string]any{"customer_id": customer})
	require.Equal(a.t, http.StatusOK, code, out)
	return out["contacts"].([]any)
}

func (a *crmApp) openInvoice(customer string) string {
	a.t.Helper()
	id := uuid.NewString()
	a.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, customer_name, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at, due_at)
		VALUES ($1, $2, $3, $4, 'Bakery', $5, 'sales', 'sent', $6::jsonb, 100, 14, 114, 0, 114, 'EGP', now() - interval '40 days', now() - interval '40 days', now() - interval '20 days')`,
		id, a.tenantID, a.companyID, customer, "INV-"+id[:4], teaLine)
	return id
}

// An invoice, a statement and a reminder go to the people who get the
// customer's invoices; a quotation goes to the customer.
func TestCustomerContacts_InvoicesGoToTheChosenPeople(t *testing.T) {
	a := newCRMApp(t)
	customer := a.customer("Bakery", "hello@bakery.example")
	invoice := a.openInvoice(customer)
	sentTo := func() (to []string) {
		for _, m := range a.mail.all() {
			require.Len(t, m.To, 1)
			to = append(to, m.To[0])
		}
		a.mail.sent = nil
		return to
	}
	email := func(document, id string) map[string]any {
		return a.boss("emailSalesDocument", map[string]any{"document": document, "id": id})
	}

	email("invoice", invoice)
	require.Equal(t, []string{"hello@bakery.example"}, sentTo())

	a.boss("saveCustomerContact", map[string]any{"customer_id": customer, "name": "Ana", "role": "Orders", "email": "ana@bakery.example"})
	for _, name := range []string{"Paul", "Omar"} {
		a.boss("saveCustomerContact", map[string]any{"customer_id": customer, "name": name, "email": strings.ToLower(name) + "@bakery.example", "gets_invoices": true})
	}
	chosen := []string{"paul@bakery.example", "omar@bakery.example"}
	require.Equal(t, "paul@bakery.example, omar@bakery.example", email("invoice", invoice)["to"])
	require.Equal(t, chosen, sentTo())
	require.Equal(t, "paul@bakery.example, omar@bakery.example", a.text(`SELECT sent_to FROM invoice_emails WHERE invoice_id = $1`, invoice))
	email("statement", customer)
	require.Equal(t, chosen, sentTo())
	a.boss("sendCollectionNotice", map[string]any{"customer_id": customer, "stage": "reminder"})
	require.Equal(t, chosen, sentTo())

	quotation := uuid.NewString()
	a.exec(`INSERT INTO quotations (id, tenant_id, company_id, quotation_number, status, customer_id, customer_name, items, subtotal, tax_amount, total, currency)
		VALUES ($1, $2, $3, 'QT-9', 'sent', $4, 'Bakery', $5::jsonb, 100, 14, 114, 'EGP')`, quotation, a.tenantID, a.companyID, customer, teaLine)
	email("quotation", quotation)
	require.Equal(t, []string{"hello@bakery.example"}, sentTo())
}

func TestCustomerContacts_AreKeptAndRemoved(t *testing.T) {
	a := newCRMApp(t)
	boss := a.scope("boss", "manager")
	customer := a.customer("Bakery", "")
	add := map[string]any{"customer_id": customer, "name": "  Ana ", "role": "Owner", "email": "Ana@Bakery.example", "phone": "+20 100", "gets_invoices": true}

	// Two clicks at once add one person.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if code, out := a.call(boss, "saveCustomerContact", add); code != http.StatusOK {
				t.Error(code, out)
			}
		})
	}
	wg.Wait()
	list := a.contacts(boss, customer)
	require.Len(t, list, 1)
	ana := list[0].(map[string]any)
	require.Equal(t, "Ana", ana["name"])
	require.Equal(t, "ana@bakery.example", ana["email"])

	a.refused(http.StatusUnprocessableEntity, "saveCustomerContact", map[string]any{"customer_id": customer, "name": " "})
	a.refused(http.StatusUnprocessableEntity, "saveCustomerContact", map[string]any{"customer_id": customer, "name": "Bo", "email": "nope"})
	a.refused(http.StatusUnprocessableEntity, "saveCustomerContact", map[string]any{"customer_id": customer, "name": "Bo", "gets_invoices": true})
	a.refused(http.StatusNotFound, "saveCustomerContact", map[string]any{"customer_id": customer, "id": "nobody", "name": "Bo"})

	changed := a.boss("saveCustomerContact", map[string]any{"customer_id": customer, "id": ana["id"], "name": "Ana B", "email": "ana@bakery.example"})
	require.Equal(t, "Ana B", changed["contacts"].([]any)[0].(map[string]any)["name"])

	a.boss("removeCustomerContact", map[string]any{"customer_id": customer, "id": ana["id"]})
	a.boss("removeCustomerContact", map[string]any{"customer_id": customer, "id": ana["id"]})
	require.Empty(t, a.contacts(boss, customer))

	a.exec(`UPDATE customers SET archived = true WHERE id = $1`, customer)
	require.Contains(t, a.refused(http.StatusConflict, "saveCustomerContact", add), "archived")
}

func TestCustomerContacts_FollowTheRolesOfTheCustomer(t *testing.T) {
	a := newCRMApp(t)
	customer := a.customer("Bakery", "hello@bakery.example")
	a.boss("saveCustomerContact", map[string]any{"customer_id": customer, "name": "Ana", "email": "ana@bakery.example", "phone": "+20 100", "gets_invoices": true})
	ana := a.contacts(a.scope("boss", "manager"), customer)[0].(map[string]any)

	clerk := a.scope("clerk", "employee")
	clerk.RoleID = seedCustomRole(a.ctx, t, a.owner, a.tenantID, `{"customer":{"email":false,"phone":false}}`, "customer:view", "customer:edit", "invoice:view", "invoice:edit")
	seen := a.contacts(clerk, customer)[0].(map[string]any)
	require.Empty(t, seen["email"])
	require.Empty(t, seen["phone"])
	// A change by someone who does not see the address keeps it.
	code, out := a.call(clerk, "saveCustomerContact", map[string]any{"customer_id": customer, "id": ana["id"], "name": "Ana B", "gets_invoices": true})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, "ana@bakery.example", a.text(`SELECT email FROM customer_contacts WHERE id = $1`, ana["id"]))
	code, sent := a.call(clerk, "emailSalesDocument", map[string]any{"document": "invoice", "id": a.openInvoice(customer)})
	require.Equal(t, http.StatusOK, code, sent)
	require.NotContains(t, answers(t, sent, nil), "ana@bakery.example")

	reader := a.scope("reader", "employee")
	reader.RoleID = seedCustomRole(a.ctx, t, a.owner, a.tenantID, `{}`, "customer:view")
	code, out = a.call(reader, "saveCustomerContact", map[string]any{"customer_id": customer, "name": "Bo"})
	require.Equal(t, http.StatusForbidden, code, out)

	other := newCRMApp(t)
	for _, sc := range []tenant.Scope{other.scope("boss", "manager"), {TenantID: a.tenantID, CompanyID: other.companyID, UserID: "boss", Role: "manager"}} {
		code, out = other.call(sc, "listCustomerContacts", map[string]any{"customer_id": customer})
		require.Equal(t, http.StatusNotFound, code, out)
	}
}

// One address the mail server refuses does not hold the others back.
func TestCustomerContacts_OneRefusedAddressIsNamed(t *testing.T) {
	a := newCRMApp(t)
	customer := a.customer("Bakery", "")
	invoice := a.openInvoice(customer)
	a.mail.refuse = "gone@bakery.example"
	out := a.boss("emailSalesDocument", map[string]any{"document": "invoice", "id": invoice, "to": "one@bakery.example; gone@bakery.example"})
	require.Equal(t, "one@bakery.example", out["to"])
	require.Equal(t, "gone@bakery.example", out["not_delivered"])
	require.Equal(t, "one@bakery.example", a.text(`SELECT sent_to FROM invoice_emails WHERE invoice_id = $1`, invoice))
	a.refused(http.StatusUnprocessableEntity, "emailSalesDocument", map[string]any{"document": "invoice", "id": invoice, "to": "one@bakery.example; nobody"})
}
