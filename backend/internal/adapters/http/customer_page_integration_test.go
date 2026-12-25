//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	customersmodule "github.com/LinearBits/linear-erp/internal/modules/customers"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	loyaltymodule "github.com/LinearBits/linear-erp/internal/modules/loyalty"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltyservice "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	ticketsmodule "github.com/LinearBits/linear-erp/internal/modules/tickets"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// customerWorld is a company with a customer page, and the apps its parts come
// from. off names the apps that are switched off.
type customerWorld struct {
	*commsWorld
	link string
	off  map[string]bool
	// pay takes online payments through stripe, a stand-in.
	pay    *onlinepay.Service
	stripe *stripeSim
}

func newCustomerWorld(t *testing.T) *customerWorld {
	t.Helper()
	w := &customerWorld{off: map[string]bool{}, stripe: newStripeSim()}
	enabled := func(_ context.Context, _, plugin string) (bool, error) { return !w.off[plugin], nil }
	w.commsWorld = newCommsWorld(t,
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			d.PluginEnabled = enabled
			w.pay = onlinepay.New(d.Config, d.DB, d.TxMgr, nil, d.Clock.Now, onlinepay.NewStripe(w.stripe, ""))
			d.OnlinePay = w.pay
			d.Registry.Register(plugincaps.CapCustomerPapers, salesservice.NewService(d).(plugincaps.CustomerPapersPort))
			loyalty := loyaltymodule.NewModule(d, loyaltyservice.NewService(d, loyaltyrepo.NewPostgresRepository(d.DB, nil)), loyaltyservice.NewDomain(d))
			loyalty.RegisterCapabilities(d.Registry, nil)
			customers := customersservice.NewService(d)
			customersmodule.RegisterCRUDServices(d.EntityCRUD, customers)
			return customersmodule.NewModule(d, customers)
		},
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			m := ticketsmodule.NewModule(d)
			m.RegisterCapabilities(d.Registry, nil)
			return m
		},
	)
	w.exec(`UPDATE companies SET email = 'hello@nile.example.com', timezone = 'Africa/Cairo', currency = 'EGP' WHERE id = $1`, w.companyID)
	w.link = w.call("saveCustomerPage", map[string]any{"open": true, "message": "Ask at the desk."})["link"].(string)
	return w
}

// customer adds a customer of a company with an email address.
func (w *customerWorld) customer(companyID, name, address string) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) SELECT $1, tenant_id, id, $3, $4 FROM companies WHERE id = $2`,
		id, companyID, name, address)
	return id
}

func (w *customerWorld) invoice(customer, number, kind, status string, owed float64) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, invoice_type, status, items, subtotal, tax, total, amount_paid, balance_due, currency, invoice_date, issued_at, due_at)
		SELECT $1, tenant_id, company_id, id, $3, $4, $5, $6::jsonb, 100, 14, 114, 114 - $7::numeric, $7, 'EGP', '2026-05-04', '2026-05-04', '2026-05-20' FROM customers WHERE id = $2`,
		id, customer, number, kind, status, teaLine, owed)
	return id
}

func (w *customerWorld) order(customer, number, status string) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO sales_orders (id, tenant_id, company_id, customer_id, customer_name, order_number, status, items, subtotal, tax_amount, total, order_date)
		SELECT $1, tenant_id, company_id, id, full_name, $3, $4, $5::jsonb, 100, 14, 114, '2026-05-02' FROM customers WHERE id = $2`, id, customer, number, status, teaLine)
	return id
}

func (w *customerWorld) ticketOf(customer, subject string, internal bool) string {
	return w.ticket(map[string]any{"customer_id": customer, "subject": subject, "is_internal": internal, "description": "Private words of the desk"})
}

// ask types an address on the page and delivers what it queued.
func (w *customerWorld) ask(ip, address string) (int, string) {
	w.t.Helper()
	code, _, raw := w.visit(ip, http.MethodPost, "/customer-pages/"+w.link+"/send", map[string]any{"email": address})
	w.deliver()
	return code, raw
}

var pageLink = regexp.MustCompile(`https://shop\.example\.com/erp/my/([\w-]+)#([\w-]{43})`)

// lastToken is the token in the last mail to address.
func (w *customerWorld) lastToken(address string) string {
	w.t.Helper()
	for _, m := range slices.Backward(w.box.To(address)) {
		if found := pageLink.FindStringSubmatch(m.Text); found != nil {
			require.Contains(w.t, m.HTML, found[2])
			return found[2]
		}
	}
	require.Fail(w.t, "no link was sent to "+address)
	return ""
}

func (w *customerWorld) use(path string, body map[string]any) (int, map[string]any, string) {
	return w.visit("41.0.0.9", http.MethodPost, "/customer-visits/"+path, body)
}

// enter opens a fresh link of the customer with address and returns the visit.
func (w *customerWorld) enter(address string) string {
	w.t.Helper()
	code, raw := w.ask("41.0.0.1", address)
	require.Equal(w.t, http.StatusOK, code, raw)
	code, out, raw := w.use("open", map[string]any{"token": w.lastToken(address)})
	require.Equal(w.t, http.StatusOK, code, raw)
	return out["session"].(string)
}

func (w *customerWorld) view(session string) (int, map[string]any, string) {
	return w.use("view", map[string]any{"session": session})
}

func TestCustomerPageIsClosedUntilOpened(t *testing.T) {
	w := newCustomerWorld(t)
	w.exec(`DELETE FROM customer_pages WHERE company_id = $1`, w.companyID)
	require.Equal(t, map[string]any{"link": "", "open": false, "message": "", "emails_on": true}, w.call("getCustomerPage", nil))
	require.Contains(t, w.refuse(http.MethodPost, "/functions/replaceCustomerPageLink", nil), "save")
	w.box.Off(true)
	require.Contains(t, w.refuse(http.MethodPost, "/functions/saveCustomerPage", map[string]any{"open": true}), "Email is not set up")
	w.box.Off(false)

	link := w.call("saveCustomerPage", map[string]any{"open": true, "message": "Ask at the desk."})["link"].(string)
	show := func(link string) (int, map[string]any, string) {
		return w.visit("10.0.0.1", http.MethodGet, "/customer-pages/"+link, nil)
	}
	code, page, raw := show(link)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "Ask at the desk.", page["message"])
	require.Equal(t, "Nile Repairs", page["company"].(map[string]any)["name"])
	require.NotContains(t, raw, w.tenantID)
	require.NotContains(t, raw, w.companyID)

	// Closed, replaced and made-up links answer alike, for reading and asking.
	w.call("saveCustomerPage", map[string]any{"open": false})
	_, _, closed := show(link)
	_, _, askClosed := w.visit("10.0.0.1", http.MethodPost, "/customer-pages/"+link+"/send", map[string]any{"email": "a@example.com"})
	fresh := w.call("saveCustomerPage", map[string]any{"open": true})["link"]
	require.Equal(t, link, fresh, "saving keeps the address")
	w.call("replaceCustomerPageLink", nil)
	_, _, replaced := show(link)
	code, _, madeUp := show(strings.Repeat("x", 16))
	require.Equal(t, http.StatusNotFound, code)
	require.Equal(t, []string{madeUp, madeUp, madeUp}, []string{closed, replaced, askClosed})

	link = w.call("getCustomerPage", nil)["link"].(string)
	for _, shut := range []string{
		`UPDATE tenants SET is_active = $2 WHERE id = $1`, `UPDATE companies SET is_active = $2 WHERE tenant_id = $1`,
	} {
		w.exec(shut, w.tenantID, false)
		_, _, got := show(link)
		require.Equal(t, madeUp, got, shut)
		w.exec(shut, w.tenantID, true)
	}
	w.off["customers"] = true
	_, _, got := show(link)
	require.Equal(t, madeUp, got, "the app is off")
}

func TestCustomerPageShowsACustomerTheirOwnRecords(t *testing.T) {
	w := newCustomerWorld(t)
	w.setting("sales", "payment_instructions", `"Bank of Nile, EG12 0000"`)
	mona, other := w.customer(w.companyID, "Mona", "Mona@Example.com"), w.customer(w.companyID, "Private Person", "other@example.com")
	invoice := w.invoice(mona, "INV-1", "sales", "sent", 114)
	w.invoice(mona, "INV-2", "sales", "paid", 0)
	w.invoice(mona, "CN-1", "credit_note", "sent", 0)
	w.invoice(mona, "DRAFT-1", "sales", "draft", 114)
	w.invoice(other, "OTHER-1", "sales", "sent", 114)
	order := w.order(mona, "SO-7", "confirmed")
	w.order(other, "SO-OTHER", "confirmed")
	register := uuid.NewString()
	w.exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Till')`, register, w.tenantID, w.companyID)
	for _, sale := range []struct{ customer, number, status string }{{mona, "R-1", "completed"}, {mona, "R-HELD", "on_hold"}, {other, "R-OTHER", "completed"}} {
		w.exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, customer_id, sale_number, invoice_number, status, total, currency, sale_date)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, 25, 'EGP', '2026-05-03')`, uuid.NewString(), w.tenantID, w.companyID, register, sale.customer, sale.number, sale.status)
	}
	account := uuid.NewString()
	w.exec(`INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, total_points, tier) VALUES ($1, $2, $3, $4, 40, 'Gold')`, account, w.tenantID, w.companyID, mona)
	w.exec(`INSERT INTO loyalty_ledgers (id, tenant_id, company_id, account_id, customer_id, transaction_type, points, balance_after, reference_type, reference_id)
		VALUES ($1, $2, $3, $4, $5, 'EARN', 40, 40, 'sale', 'x')`, uuid.NewString(), w.tenantID, w.companyID, account, mona)
	ticket := w.ticketOf(mona, "The drawer jams", false)
	hidden := w.ticketOf(mona, "Watch this customer", true)
	w.comment(ticket, "We ordered the part.", false)
	w.comment(ticket, "It is here.", false)
	w.comment(ticket, "She is always late to pay.", true)

	code, raw := w.ask("41.0.0.1", "mona@example.com")
	require.Equal(t, http.StatusOK, code, raw)
	token := w.lastToken("Mona@Example.com")
	require.Equal(t, "0", w.text(`SELECT count(*)::text FROM customer_page_visits WHERE link_hash = $1 OR session_hash = $1`, token), "a working token is stored")
	require.Equal(t, "sent|0|0", w.text(`SELECT status || '|' || length(html_body) || '|' || length(text_body) FROM outbound_emails WHERE kind = 'customer_page_link'`),
		"the mail queue keeps the link")

	code, opened, raw := w.use("open", map[string]any{"token": token})
	require.Equal(t, http.StatusOK, code, raw)
	session := opened["session"].(string)
	code, page, raw := w.view(session)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "Mona", page["customer"])
	numbers := func(list string) (out []string) {
		for _, p := range records(page["papers"].(map[string]any)[list]) {
			out = append(out, p["title"].(string)+" "+p["number"].(string)+" "+p["total"].(string))
		}
		return out
	}
	require.ElementsMatch(t, []string{"Invoice INV-1 EGP 114.00", "Invoice INV-2 EGP 114.00", "Credit note CN-1 EGP 114.00"}, numbers("invoices"))
	require.Equal(t, []string{"Sales order SO-7 EGP 114.00"}, numbers("orders"))
	require.Equal(t, []string{"Purchase R-1 EGP 25.00"}, numbers("purchases"))
	for _, p := range records(page["papers"].(map[string]any)["invoices"]) {
		if p["number"] == "INV-1" {
			require.Equal(t, []any{"EGP 114.00", "20 May 2026", true, "4 May 2026"}, []any{p["owed"], p["due"], p["overdue"], p["date"]})
		} else {
			require.Nil(t, p["owed"], p)
		}
	}
	points := page["points"].(map[string]any)
	require.Equal(t, []any{40.0, "Gold", "Earned"}, []any{points["points"], points["tier"], records(points["changes"])[0]["why"]})
	require.Len(t, page["tickets"], 1)
	for _, private := range []string{"DRAFT-1", "OTHER", "HELD", "Private", "Watch this customer", hidden, w.companyID, w.tenantID, mona} {
		require.NotContains(t, raw, private)
	}

	code, _, raw = w.use("document", map[string]any{"session": session, "document": "invoice", "id": invoice})
	require.Equal(t, http.StatusOK, code, raw)
	require.Contains(t, raw, "Tea")
	require.Contains(t, raw, "Bank of Nile, EG12 0000")
	code, file, raw := w.use("pdf", map[string]any{"session": session, "document": "sales_order", "id": order})
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "Sales order SO-7.pdf", file["file_name"])
	code, thread, raw := w.use("ticket", map[string]any{"session": session, "id": ticket})
	require.Equal(t, http.StatusOK, code, raw)
	var said []any
	for _, message := range records(thread["messages"]) {
		said = append(said, message["text"])
	}
	require.Equal(t, []any{"We ordered the part.", "It is here."}, said)
	require.NotContains(t, raw, "late to pay")
	require.NotContains(t, raw, "Private words")

	// A company without a till, loyalty or a desk shows none of it.
	w.off["pos"] = true
	_, page, _ = w.view(session)
	require.Nil(t, page["papers"].(map[string]any)["purchases"])
}

func TestCustomerPageLinkOpensOnce(t *testing.T) {
	w := newCustomerWorld(t)
	w.customer(w.companyID, "Mona", "mona@example.com")
	w.ask("41.0.0.1", "mona@example.com")
	token := w.lastToken("mona@example.com")
	var in atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			switch code, _, raw := w.use("open", map[string]any{"token": token}); code {
			case http.StatusOK:
				in.Add(1)
			case http.StatusNotFound:
			default:
				t.Errorf("the second to open a link: %d %s", code, raw)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, in.Load(), "a link let in more than one")
	code, _, used := w.use("open", map[string]any{"token": token})
	require.Equal(t, http.StatusNotFound, code)
	_, _, madeUp := w.use("open", map[string]any{"token": strings.Repeat("A", 43)})
	require.Equal(t, madeUp, used, "a used link and a made-up one differ")

	// One that nobody opens in time ends.
	w.ask("41.0.0.1", "mona@example.com")
	late := w.lastToken("mona@example.com")
	w.now = w.now.Add(31 * time.Minute)
	code, _, _ = w.use("open", map[string]any{"token": late})
	require.Equal(t, http.StatusNotFound, code)
}

func TestCustomerPageDoesNotSayWhoIsACustomer(t *testing.T) {
	w := newCustomerWorld(t)
	w.customer(w.companyID, "Mona", "mona@example.com")
	for name, change := range map[string]string{
		"blocked": `status = 'blocked'`, "archived": `archived = true`, "deleted": `deleted_at = now()`, "erased": `anonymized_at = now()`,
	} {
		w.exec(`UPDATE customers SET `+change+` WHERE id = $1`, w.customer(w.companyID, name, name+"@example.com"))
	}
	_, known := w.ask("41.0.1.1", "mona@example.com")
	require.Len(t, w.box.Sent(), 1)
	for _, address := range []string{"nobody@example.com", "blocked@example.com", "archived@example.com", "deleted@example.com", "erased@example.com"} {
		started := time.Now()
		code, raw := w.ask("41.0.1.2", address)
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, known, raw, address)
		require.GreaterOrEqual(t, time.Since(started), 400*time.Millisecond, "%s is answered sooner", address)
	}
	require.Len(t, w.box.Sent(), 1, "somebody else was written to")
	code, _ := w.ask("41.0.1.2", "not an address")
	require.Equal(t, http.StatusUnprocessableEntity, code)
}

func TestCustomerPageOpensNothingOfAnother(t *testing.T) {
	w := newCustomerWorld(t)
	mona, other := w.customer(w.companyID, "Mona", "mona@example.com"), w.customer(w.companyID, "Omar", "omar@example.com")
	sister := uuid.NewString()
	w.exec(`INSERT INTO companies (id, tenant_id, name, currency, is_active) VALUES ($1, $2, 'Sister Shop', 'EGP', true)`, sister, w.tenantID)
	tenant2, company2 := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, tenant2, company2, "IT Else", "Elsewhere")
	// The same person is a customer of three companies.
	atSister, elsewhere := w.customer(sister, "Mona", "mona@example.com"), w.customer(company2, "Mona", "mona@example.com")
	own := w.invoice(mona, "INV-1", "sales", "sent", 114)
	session := w.enter("mona@example.com")
	require.Len(t, w.box.Sent(), 1, "another company's card was written to")

	code, _, raw := w.use("document", map[string]any{"session": session, "document": "invoice", "id": own})
	require.Equal(t, http.StatusOK, code, raw)
	ticket := w.ticketOf(other, "Not hers", false)
	for name, id := range map[string]string{
		"another customer": w.invoice(other, "INV-2", "sales", "sent", 114), "another company": w.invoice(atSister, "INV-3", "sales", "sent", 114),
		"another workspace": w.invoice(elsewhere, "INV-4", "sales", "sent", 114), "her draft": w.invoice(mona, "INV-5", "sales", "draft", 114),
		"nothing": uuid.NewString(),
	} {
		for _, path := range []string{"document", "pdf"} {
			code, _, raw := w.use(path, map[string]any{"session": session, "document": "invoice", "id": id})
			require.Equal(t, http.StatusNotFound, code, "%s of %s: %s", path, name, raw)
		}
	}
	code, _, _ = w.use("document", map[string]any{"session": session, "document": "quotation", "id": own})
	require.Equal(t, http.StatusNotFound, code)
	code, _, _ = w.use("ticket", map[string]any{"session": session, "id": ticket})
	require.Equal(t, http.StatusNotFound, code)
	_, _, raw = w.view(session)
	for _, foreign := range []string{"INV-2", "INV-3", "INV-4", "INV-5", "Not hers"} {
		require.NotContains(t, raw, foreign)
	}

	// A visit is no link, and a link is no visit. Naming a customer changes nothing.
	w.ask("41.0.0.1", "omar@example.com")
	token := w.lastToken("omar@example.com")
	code, _, _ = w.view(token)
	require.Equal(t, http.StatusNotFound, code)
	code, _, _ = w.use("open", map[string]any{"token": session})
	require.Equal(t, http.StatusNotFound, code)
	_, page, _ := w.use("view", map[string]any{"session": session, "customer_id": other})
	require.NotEqual(t, "Omar", page["customer"])

	// The page of the other company opens nothing of this one's customers.
	elsewhereLink := "elsewhere-" + company2[:8]
	w.exec(`INSERT INTO customer_pages (tenant_id, company_id, link_token, is_open) VALUES ($1, $2, $3, true)`, tenant2, company2, elsewhereLink)
	before := len(w.box.Sent())
	_, _, _ = w.visit("41.0.0.7", http.MethodPost, "/customer-pages/"+elsewhereLink+"/send", map[string]any{"email": "omar@example.com"})
	w.deliver()
	require.Len(t, w.box.Sent(), before)

	for who, want := range map[string]bool{w.tenantID: true, tenant2: false} {
		as := tenant.WithScope(w.ctx, tenant.Scope{TenantID: who})
		for _, table := range []string{"customer_pages", "customer_page_visits"} {
			var n int
			require.NoError(t, w.app.QueryRow(as, `SELECT count(*) FROM `+table+` WHERE tenant_id = $1`, w.tenantID).Scan(&n))
			require.Equal(t, want, n > 0, "%s as %s", table, who)
		}
	}
}

func TestCustomerPageVisitEnds(t *testing.T) {
	w := newCustomerWorld(t)
	mona := w.customer(w.companyID, "Mona", "mona@example.com")
	in := func(session string) bool {
		code, _, raw := w.view(session)
		require.Contains(t, []int{http.StatusOK, http.StatusNotFound}, code, raw)
		return code == http.StatusOK
	}
	set := func(change string) func() {
		return func() { w.exec(`UPDATE customers SET `+change+` WHERE id = $1`, mona) }
	}
	session := w.enter("mona@example.com")
	for _, tc := range []struct {
		name       string
		shut, back func()
	}{
		{"another address on the card", set(`email = 'thief@example.com'`), set(`email = 'MONA@example.com '`)},
		{"no address", set(`email = NULL`), set(`email = 'mona@example.com'`)},
		{"blocked", set(`status = 'blocked'`), set(`status = 'active'`)},
		{"archived", set(`archived = true`), set(`archived = false`)},
		{"the page closed", func() { w.call("saveCustomerPage", map[string]any{"open": false}) }, func() { w.call("saveCustomerPage", map[string]any{"open": true}) }},
		{"the workspace suspended", func() { w.exec(`UPDATE tenants SET is_active = false WHERE id = $1`, w.tenantID) }, func() { w.exec(`UPDATE tenants SET is_active = true WHERE id = $1`, w.tenantID) }},
		{"an hour later", func() { w.now = w.now.Add(61 * time.Minute) }, func() { w.now = w.now.Add(-61 * time.Minute) }},
	} {
		require.True(t, in(session), "before %s", tc.name)
		tc.shut()
		require.False(t, in(session), "%s keeps the visit", tc.name)
		tc.back()
	}
	require.True(t, in(session))
	code, _, _ := w.use("leave", map[string]any{"session": session})
	require.Equal(t, http.StatusOK, code)
	require.False(t, in(session), "she left")
	code, _, _ = w.use("leave", map[string]any{"session": session})
	require.Equal(t, http.StatusOK, code)
}

func TestCustomerPageCapsWhatOneAddressIsSent(t *testing.T) {
	w := newCustomerWorld(t)
	mona := w.customer(w.companyID, "Mona", "mona@example.com")
	w.customer(w.companyID, "Mona's Bakery", "mona@example.com")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			_, _, _ = w.visit(fmt.Sprintf("41.1.0.%d", i), http.MethodPost, "/customer-pages/"+w.link+"/send", map[string]any{"email": "mona@example.com"})
		})
	}
	wg.Wait()
	w.deliver()
	mails := w.box.To("mona@example.com")
	require.Len(t, mails, 5)
	var names int
	for _, m := range mails {
		if strings.Contains(m.Text, "Mona's Bakery") {
			names++
		}
	}
	require.Positive(t, names, "the second card got no link")
	require.Contains(t, w.refuse(http.MethodPost, "/functions/sendCustomerPageLink", map[string]any{"customer_id": mona}), "tomorrow")
	w.now = w.now.Add(25 * time.Hour)
	w.call("sendCustomerPageLink", map[string]any{"customer_id": mona})
	w.deliver()
	require.Len(t, w.box.To("mona@example.com"), 6)
}

func TestCustomerPageStaffSendAndEnd(t *testing.T) {
	w := newCustomerWorld(t)
	mona, silent := w.customer(w.companyID, "Mona", "mona@example.com"), w.customer(w.companyID, "No Mail", "")
	of := map[string]any{"customer_id": mona}
	send := func(id string) string {
		return w.refuse(http.MethodPost, "/functions/sendCustomerPageLink", map[string]any{"customer_id": id})
	}
	require.Contains(t, send(silent), "no email address")
	require.Contains(t, send(uuid.NewString()), "not found")
	sister := uuid.NewString()
	w.exec(`INSERT INTO companies (id, tenant_id, name, currency, is_active) VALUES ($1, $2, 'Sister Shop', 'EGP', true)`, sister, w.tenantID)
	require.Contains(t, send(w.customer(sister, "Hers", "hers@example.com")), "not found")
	blocked := w.customer(w.companyID, "Blocked", "blocked@example.com")
	w.exec(`UPDATE customers SET status = 'blocked' WHERE id = $1`, blocked)
	require.Contains(t, send(blocked), "blocked")
	w.call("saveCustomerPage", map[string]any{"open": false})
	require.Contains(t, send(mona), "closed")
	w.call("saveCustomerPage", map[string]any{"open": true})

	state := func(want string) map[string]any {
		t.Helper()
		list := records(w.call("listCustomerPageVisits", of)["visits"])
		require.NotEmpty(t, list)
		require.Equal(t, want, list[0]["state"], list[0])
		return list[0]
	}
	w.call("sendCustomerPageLink", of)
	require.Equal(t, "mona@example.com", state("sent")["sent_to"])
	require.Equal(t, "1", w.text(`SELECT count(*)::text FROM audit_logs WHERE entity_id = $1 AND action = 'customer_page_link_sent'`, mona))
	w.deliver()
	code, out, raw := w.use("open", map[string]any{"token": w.lastToken("mona@example.com")})
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "41.0.0.9", state("inside")["ip_address"])

	// Ending it stops the visit and a link that is still on its way.
	w.now = w.now.Add(time.Second)
	w.call("sendCustomerPageLink", of)
	w.call("endCustomerPageVisits", of)
	state("ended")
	code, _, _ = w.view(out["session"].(string))
	require.Equal(t, http.StatusNotFound, code)
	before := len(w.box.Sent())
	w.deliver()
	require.Len(t, w.box.Sent(), before, "a link that was taken back went out")
	w.call("endCustomerPageVisits", of)
	require.Equal(t, "1", w.text(`SELECT count(*)::text FROM audit_logs WHERE entity_id = $1 AND action = 'customer_page_visits_ended'`, mona))

	w.now = w.now.Add(time.Second)
	w.box.Fail(func(email.Message) error { return email.Permanent(fmt.Errorf("no such mailbox")) })
	w.call("sendCustomerPageLink", of)
	w.deliver()
	require.NotEmpty(t, state("failed")["mail_error"])
}

// The address on a card opens the customer's papers, so somebody who may not
// see those does not choose it: not on the card, and not by joining the card to
// one of their own.
func TestCustomerPageAddressIsChosenByWhoMaySeeThePapers(t *testing.T) {
	w := newCustomerWorld(t)
	mona, own := w.customer(w.companyID, "Mona", "mona@example.com"), w.customer(w.companyID, "Clerk", "clerk@example.com")
	w.invoice(mona, "INV-7", "sales", "sent", 114)
	cards := []string{"customer:view", "customer:edit", "customer:archive"}
	clerk := seedCustomRole(w.ctx, t, w.db, w.tenantID, `{}`, cards...)
	desk := seedCustomRole(w.ctx, t, w.db, w.tenantID, `{}`, append(cards, "invoice:view", "salesorder:view", "sale:view")...)
	send := func(role, method, path string, body map[string]any) (int, string) {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw)).WithContext(w.asRole(role))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		w.api.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	save := func(role string, fields map[string]any) (int, string) {
		return send(role, http.MethodPatch, "/entities/Customer/"+mona, fields)
	}
	refused := func(code int, raw string) {
		t.Helper()
		require.Equal(t, http.StatusForbidden, code, raw)
		require.Contains(t, raw, "opens the customer's own page")
		require.Equal(t, "mona@example.com", w.text(`SELECT email FROM customers WHERE id = $1 AND NOT archived`, mona))
	}

	refused(save(clerk, map[string]any{"email": "clerk2@example.com"}))
	refused(send(clerk, http.MethodPost, "/functions/mergeCustomers", map[string]any{"keep_id": own, "join_id": mona}))
	code, raw := save(clerk, map[string]any{"phone": "+201001234567", "email": " Mona@Example.com"})
	require.Equal(t, http.StatusOK, code, raw)

	code, raw = save(desk, map[string]any{"email": "mona@work.example.com"})
	require.Equal(t, http.StatusOK, code, raw)
	_, _, raw = w.view(w.enter("mona@work.example.com"))
	require.Contains(t, raw, "INV-7")

	// With the page closed the address opens nothing.
	w.call("saveCustomerPage", map[string]any{"open": false})
	code, raw = save(clerk, map[string]any{"email": "mona@home.example.com"})
	require.Equal(t, http.StatusOK, code, raw)
}

// A customer pays one of their own invoices from their page and comes back to
// that page. This world keeps no books, so money that arrives waits for the
// company: what matters here is whose invoice can be paid, and where from.
func TestCustomerPage_PaysAnInvoiceOnline(t *testing.T) {
	w := newCustomerWorld(t)
	ada, bob := w.customer(w.companyID, "Ada", "ada@example.com"), w.customer(w.companyID, "Bob", "bob@example.com")
	own, others := w.invoice(ada, "INV-1", "sales", "partially_paid", 74), w.invoice(bob, "INV-2", "sales", "sent", 114)
	order := w.order(ada, "SO-1", "confirmed")
	session := w.enter("ada@example.com")
	ask := func(path, document, id string) (int, map[string]any, string) {
		return w.use(path, map[string]any{"session": session, "document": document, "id": id})
	}

	code, doc, raw := ask("document", "invoice", own)
	require.Equal(t, http.StatusOK, code, raw)
	require.Nil(t, doc["online"], "an invoice was offered for payment before the company takes payments")
	code, _, raw = ask("pay", "invoice", own)
	require.Equal(t, http.StatusConflict, code, raw)

	key := "sk_test_" + strings.Repeat("2", 20)
	w.stripe.keys[key] = true
	on := true
	_, err := w.pay.Save(tenant.WithScope(w.ctx, tenant.Scope{TenantID: w.tenantID, CompanyID: w.companyID, UserID: "it-comms"}),
		onlinepay.Change{SecretKey: key, WebhookSecret: "whsec_" + strings.Repeat("A", 24), PayInvoices: &on})
	require.NoError(t, err)

	code, doc, raw = ask("document", "invoice", own)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, map[string]any{"state": "ready", "amount": "EGP 74.00", "partly": true}, doc["online"])
	code, out, raw := ask("pay", "invoice", own)
	require.Equal(t, http.StatusOK, code, raw)
	id, ok := strings.CutPrefix(out["url"].(string), "https://checkout.stripe.com/c/pay/")
	require.True(t, ok, raw)
	opened := w.stripe.get(id)
	require.Equal(t, []any{int64(7400), "EGP", "Invoice INV-1"}, []any{opened.amount, opened.currency, opened.name})
	require.Equal(t, "https://shop.example.com/erp/my/"+w.link+"?pay=done", opened.success)
	require.Equal(t, "https://shop.example.com/erp/my/"+w.link+"?pay=back", opened.cancel)
	require.NotContains(t, opened.success+opened.cancel+opened.reference, session)

	code, _, raw = ask("pay", "invoice", others)
	require.Equal(t, http.StatusNotFound, code, raw)
	code, _, raw = ask("paid", "invoice", others)
	require.Equal(t, http.StatusNotFound, code, raw)
	code, _, raw = ask("pay", "sales_order", order)
	require.Equal(t, http.StatusConflict, code, raw)
	code, _, raw = w.use("pay", map[string]any{"session": strings.Repeat("a", 43), "document": "invoice", "id": own})
	require.Equal(t, http.StatusNotFound, code, raw)
	require.Equal(t, 1, w.stripe.opened())

	// Back without paying, then back after paying.
	code, doc, raw = ask("paid", "invoice", own)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "ready", doc["online"].(map[string]any)["state"])
	w.stripe.pay(id)
	code, doc, raw = ask("paid", "invoice", own)
	require.Equal(t, http.StatusOK, code, raw)
	require.Equal(t, "received", doc["online"].(map[string]any)["state"])
	code, _, raw = ask("pay", "invoice", own)
	require.Equal(t, http.StatusConflict, code, raw)
	require.Equal(t, 1, w.stripe.opened(), "money that arrived was asked for again")
}
