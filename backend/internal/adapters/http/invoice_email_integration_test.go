//go:build integration

package http_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	subservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// pdfMailbox is the host's mail service, which keeps what it was asked to send.
type pdfMailbox struct {
	mu   sync.Mutex
	sent []email.Message
	fail error
	// refuse is an address the server does not take mail for, and refusal what
	// it answers.
	refuse  string
	refusal error
	// during runs while an email is on its way.
	during func()
}

func (m *pdfMailbox) service() *email.Service {
	return email.NewService(email.NewDeliverer(email.Config{
		ExternalSendFunc: func(context.Context, string, string, string) error { return errors.New("sent without its files") },
		ExternalMessageFunc: func(_ context.Context, message email.Message) (string, error) {
			if m.during != nil {
				m.during()
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.fail != nil {
				return "", m.fail
			}
			if m.refuse != "" && message.To[0] == m.refuse {
				if m.refusal != nil {
					return "", m.refusal
				}
				return "", errors.New("no such mailbox")
			}
			m.sent = append(m.sent, message)
			return "sent", nil
		},
	}))
}

func (m *pdfMailbox) all() []email.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]email.Message(nil), m.sent...)
}

// runQueue is a turn of the job that sends queued invoices.
func (f *pdfFlow) runQueue() {
	f.t.Helper()
	only := func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }
	require.NoError(f.t, salesservice.SendQueuedInvoices(f.ctx, f.deps.DB, f.sales.(salesservice.QueuedInvoiceSender), only))
}

func (f *pdfFlow) queue(invoice, notify string) {
	f.t.Helper()
	require.NoError(f.t, f.emails().QueueInvoiceEmail(f.as(f.scope("", "")), plugincaps.InvoiceEmailRequest{InvoiceID: invoice, NotifyUserID: notify}))
}

func (f *pdfFlow) emails() plugincaps.InvoiceEmailPort {
	return salesservice.NewInvoiceEmailQueue(f.deps.DB, f.deps.TxMgr)
}

// emailOf is what the invoice's page is told of its email.
func (f *pdfFlow) emailOf(invoice string) map[string]any {
	f.t.Helper()
	code, out := f.call(f.scope("boss", "manager"), "getInvoiceEmail", map[string]any{"invoice_id": invoice})
	require.Equal(f.t, http.StatusOK, code, out)
	return out
}

func (f *pdfFlow) notices() (titles []string) {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT title || ' | ' || message FROM notifications WHERE tenant_id = $1::uuid ORDER BY created_at`, f.tenantID)
	require.NoError(f.t, err)
	defer rows.Close()
	for rows.Next() {
		var title string
		require.NoError(f.t, rows.Scan(&title))
		titles = append(titles, title)
	}
	return titles
}

// A subscription's invoice is emailed after the renewal has committed, once,
// however often and by however many servers the jobs run, and falls due by the
// subscription's terms.
func TestInvoiceEmail_SubscriptionInvoiceGoesOutOnce(t *testing.T) {
	f := newPDFFlow(t)
	seedSaleJournalChart(f.ctx, t, f.owner, f.tenantID, f.company, []saleJournalAccount{
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"4000", "Subscription Revenue", "revenue", "sales_revenue"},
	})
	f.exec(`UPDATE companies SET settings = '{"subscription_email_invoices": true}', timezone = 'UTC' WHERE id = $1`, f.company)
	f.deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(f.owner))
	customer := f.customer("boss")
	subscribe := func(choice string) string {
		id := uuid.NewString()
		f.exec(`INSERT INTO customer_subscriptions (id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, plan_name, next_billing_date, payment_terms, email_invoices, created_by_id)
			VALUES ($1, $2, $3, 'active', 'monthly', 150, 'EGP', $4, 'Gold', '2026-10-04', 'net_15', $5, 'boss')`, id, f.tenantID, f.company, customer, choice)
		return id
	}
	mailed, quiet := subscribe("company"), subscribe("no")

	invoices := financeservice.NewService(f.deps, financerepo.NewRepository(f.deps.DB)).Invoices()
	job := subservice.NewRenewalJob(f.deps.DB, f.deps.TxMgr, func() subservice.InvoiceCreator { return invoices }, nil).
		WithInvoiceEmails(func(context.Context) (plugincaps.InvoiceEmailPort, bool, error) { return f.emails(), true, nil })
	day := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	for _, id := range []string{mailed, mailed, quiet} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := job.ProcessSubscription(f.ctx, id, f.tenantID, f.company, day); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	require.Empty(t, f.mail.all(), "an email left inside the renewal")
	of := func(subscription string) (id string, due time.Time) {
		require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT id, due_at FROM invoices WHERE subscription_id = $1`, subscription).Scan(&id, &due))
		return id, due
	}
	invoice, due := of(mailed)
	require.Equal(t, "2026-10-19", due.UTC().Format(time.DateOnly), "net 15")
	require.Equal(t, "queued", f.emailOf(invoice)["state"])
	other, _ := of(quiet)
	require.Empty(t, f.emailOf(other)["state"], "a subscription set to no email")

	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			only := func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }
			_ = salesservice.SendQueuedInvoices(f.ctx, f.deps.DB, f.sales.(salesservice.QueuedInvoiceSender), only)
		}()
	}
	wg.Wait()
	f.queue(invoice, "boss")
	f.runQueue()
	sent := f.mail.all()
	require.Len(t, sent, 1)
	require.Equal(t, []string{"ada@example.test"}, sent[0].To)
	require.Contains(t, sent[0].Subject, "Nile")
	require.Equal(t, "invoice/"+f.tenantID+"/"+invoice, sent[0].IdempotencyKey)
	require.Len(t, sent[0].Attachments, 1)
	state := f.emailOf(invoice)
	require.Equal(t, "sent", state["state"])
	require.Equal(t, "ada@example.test", state["sent_to"])
	_, copied := f.pdf(f.scope("boss", "manager"), "getSalesDocumentPdf", map[string]any{"document": "invoice", "id": invoice})
	require.True(t, bytes.Equal(copied, sent[0].Attachments[0].Content), "the download is not what the customer was sent")
}

func TestInvoiceEmail_RolledBackInvoiceIsNotSent(t *testing.T) {
	f := newPDFFlow(t)
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	undone := errors.New("undone")
	err := f.deps.TxMgr.WithTx(f.as(f.scope("", "")), func(ctx context.Context, _ db.Tx) error {
		if err := f.emails().QueueInvoiceEmail(ctx, plugincaps.InvoiceEmailRequest{InvoiceID: invoice}); err != nil {
			return err
		}
		return undone
	})
	require.ErrorIs(t, err, undone)
	f.runQueue()
	require.Empty(t, f.mail.all())
	require.Empty(t, f.emailOf(invoice)["state"])
}

// A person who sends an invoice that is queued sends it: the queue does not
// send it again. While it is on its way a second click is told so.
func TestInvoiceEmail_ByHandTakesItsPlaceInTheQueue(t *testing.T) {
	f := newPDFFlow(t)
	manager := f.scope("boss", "manager")
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, "boss")
	send := map[string]any{"document": "invoice", "id": invoice, "to": "accounts@example.test"}
	f.mail.during = func() {
		f.mail.during = nil
		if code, out := f.call(manager, "emailSalesDocument", send); code != http.StatusConflict {
			t.Errorf("second click: %d %v", code, out)
		}
		f.runQueue()
	}
	code, out := f.call(manager, "emailSalesDocument", send)
	require.Equal(t, http.StatusOK, code, out)
	f.runQueue()
	require.Len(t, f.mail.all(), 1)
	require.Equal(t, "accounts@example.test", f.emailOf(invoice)["sent_to"])

	// Asked for again on purpose, it goes again; a failed one keeps what is known.
	code, out = f.call(manager, "emailSalesDocument", send)
	require.Equal(t, http.StatusOK, code, out)
	require.Len(t, f.mail.all(), 2)
	f.mail.fail = errors.New("smtp: refused")
	code, _ = f.call(manager, "emailSalesDocument", send)
	require.Equal(t, http.StatusInternalServerError, code)
	require.Equal(t, "sent", f.emailOf(invoice)["state"])
	fresh := f.invoice("sales", "sent", f.customer("boss"))
	code, out = f.call(manager, "emailSalesDocument", map[string]any{"document": "invoice", "id": fresh})
	require.Equal(t, http.StatusInternalServerError, code, out)
	require.Empty(t, f.emailOf(fresh)["state"])
}

func TestInvoiceEmail_FailuresAreRetriedThenTold(t *testing.T) {
	f := newPDFFlow(t)
	crud.RegisterEntity("Notification", "system", f.deps)
	f.mail.fail = errors.New("smtp: connection refused")
	down := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(down, "boss")
	due := func(invoice string) {
		f.exec(`UPDATE invoice_emails SET next_attempt_at = now() WHERE invoice_id = $1`, invoice)
	}
	for attempt := 1; attempt <= 4; attempt++ {
		f.runQueue()
		state := f.emailOf(down)
		require.Equal(t, "queued", state["state"], "attempt %d: %v", attempt, state)
		require.NotEmpty(t, state["next_attempt_at"])
		f.runQueue() // not due yet
		var attempts int
		require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT attempts FROM invoice_emails WHERE invoice_id = $1`, down).Scan(&attempts))
		require.Equal(t, attempt, attempts)
		due(down)
	}
	require.Empty(t, f.notices(), "told before it was given up")
	f.runQueue()
	require.Equal(t, "failed", f.emailOf(down)["state"])
	require.Len(t, f.notices(), 1)
	require.True(t, strings.HasPrefix(f.notices()[0], "Invoice INV-"+down[:4]+" was not emailed | "), f.notices()[0])

	// One that cannot be sent as it stands is given up at once.
	f.mail.fail = nil
	customer := f.customer("boss")
	f.exec(`UPDATE customers SET email = NULL WHERE id = $1`, customer)
	noAddress := f.invoice("sales", "sent", customer)
	f.queue(noAddress, "boss")
	f.runQueue()
	state := f.emailOf(noAddress)
	require.Equal(t, "failed", state["state"])
	require.Contains(t, state["problem"], "no email address")
	require.Len(t, f.notices(), 2)

	// One that was cut off while it was sent is not sent again by itself.
	cutOff := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(cutOff, "")
	f.exec(`UPDATE invoice_emails SET state = 'sending', updated_at = now() - interval '11 minutes' WHERE invoice_id = $1`, cutOff)
	f.runQueue()
	require.Empty(t, f.mail.all())
	require.Equal(t, "failed", f.emailOf(cutOff)["state"])
	require.Contains(t, f.emailOf(cutOff)["problem"], "cut off")

	// By hand it can still be sent.
	code, out := f.call(f.scope("boss", "manager"), "emailSalesDocument", map[string]any{"document": "invoice", "id": down})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, "sent", f.emailOf(down)["state"])
	require.Empty(t, f.emailOf(down)["problem"])
}

// invoiceContacts are the people at a customer who get its invoices.
type invoiceContacts []string

func (c invoiceContacts) InvoiceContacts(context.Context, string) ([]string, error) { return c, nil }

func (m *pdfMailbox) reached() (to []string) {
	for _, message := range m.all() {
		to = append(to, message.To...)
	}
	return to
}

// Of two people at a customer one gets the invoice at the first try. The next
// tries are for the other one alone, and when the last one fails too somebody
// is told.
func TestInvoiceEmail_ANextTryIsForTheOnesItDidNotReach(t *testing.T) {
	f := newPDFFlow(t)
	crud.RegisterEntity("Notification", "system", f.deps)
	f.deps.Registry.Register(plugincaps.CapInvoiceContacts, invoiceContacts{"ana@shop.example", "bo@shop.example"})
	f.mail.refuse = "bo@shop.example"
	due := func(invoice string) {
		f.exec(`UPDATE invoice_emails SET next_attempt_at = now() WHERE invoice_id = $1`, invoice)
	}
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, "boss")
	for range 5 {
		f.runQueue()
		due(invoice)
	}
	require.Equal(t, []string{"ana@shop.example"}, f.mail.reached())
	state := f.emailOf(invoice)
	require.Equal(t, "sent", state["state"])
	require.Equal(t, "ana@shop.example", state["sent_to"])
	require.NotEmpty(t, state["problem"])
	require.NotContains(t, state["problem"], "bo@shop.example", "a role may not see addresses")
	require.Len(t, f.notices(), 1)

	second := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(second, "boss")
	f.runQueue()
	require.Equal(t, "queued", f.emailOf(second)["state"])
	f.mail.refuse = ""
	due(second)
	f.runQueue()
	require.Equal(t, []string{"ana@shop.example", "ana@shop.example", "bo@shop.example"}, f.mail.reached())
	require.Equal(t, "ana@shop.example, bo@shop.example", f.emailOf(second)["sent_to"])
	require.Empty(t, f.emailOf(second)["problem"])
	sent := f.mail.all()
	require.NotEqual(t, sent[1].IdempotencyKey, sent[2].IdempotencyKey)
	require.True(t, strings.HasSuffix(sent[2].IdempotencyKey, "/bo@shop.example"), "the key of the first try: "+sent[2].IdempotencyKey)
}

// An address that does not exist is not tried five times.
func TestInvoiceEmail_ARefusalForGoodIsToldAtOnce(t *testing.T) {
	f := newPDFFlow(t)
	crud.RegisterEntity("Notification", "system", f.deps)
	f.mail.refuse, f.mail.refusal = "ada@example.test", email.Permanent(errors.New("550 no such user"))
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, "boss")
	f.runQueue()
	require.Equal(t, "failed", f.emailOf(invoice)["state"])
	require.Len(t, f.notices(), 1)
}

// What the daily limit holds back goes the next day and costs no try.
func TestInvoiceEmail_TheDailyLimitOnlyPutsItOff(t *testing.T) {
	f := newPDFFlow(t)
	crud.RegisterEntity("Notification", "system", f.deps)
	again := time.Now().Add(3 * time.Hour).UTC().Truncate(time.Second)
	f.mail.fail = &email.Refusal{Reason: "Your workspace reached the 5 emails it may send in a day.", Again: again}
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, "boss")
	f.runQueue()
	state := f.emailOf(invoice)
	require.Equal(t, "queued", state["state"], state)
	require.Contains(t, state["problem"], "reached the 5 emails")
	at, err := time.Parse(time.RFC3339, state["next_attempt_at"].(string))
	require.NoError(t, err)
	require.WithinDuration(t, again, at, time.Second)
	var attempts int
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT attempts FROM invoice_emails WHERE invoice_id = $1`, invoice).Scan(&attempts))
	require.Zero(t, attempts)
	require.Empty(t, f.notices())
}

// A company that switched sales off for itself sends none of its invoices.
func TestInvoiceEmail_ACompanyWithoutSalesSendsNone(t *testing.T) {
	f := newPDFFlow(t)
	f.queue(f.invoice("sales", "sent", f.customer("boss")), "boss")
	on := func(ctx context.Context, tenantID, _ string) bool {
		return tenantID == f.tenantID && tenant.FromContext(ctx).CompanyID != f.company
	}
	require.NoError(t, salesservice.SendQueuedInvoices(f.ctx, f.deps.DB, f.sales.(salesservice.QueuedInvoiceSender), on))
	require.Zero(t, len(f.mail.all()))
}

// The emails of a workspace that switched sales off wait, and hold up nobody
// else's however many they are.
func TestInvoiceEmail_AWorkspaceWithoutSalesHoldsUpNobody(t *testing.T) {
	f := newPDFFlow(t)
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, otherCompany, "Off", "Off")
	f.exec(`INSERT INTO invoice_emails (tenant_id, company_id, invoice_id, next_attempt_at)
		SELECT $1::uuid, $2, 'waiting-' || n, now() - interval '1 day' FROM generate_series(1, 200) n`, otherTenant, otherCompany)
	f.queue(f.invoice("sales", "sent", f.customer("boss")), "boss")
	f.runQueue()
	require.Len(t, f.mail.all(), 1)
	var waiting int
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT count(*) FROM invoice_emails WHERE tenant_id = $1::uuid AND state = 'queued'`, otherTenant).Scan(&waiting))
	require.Equal(t, 200, waiting)
	f.exec(`DELETE FROM invoice_emails WHERE tenant_id = $1::uuid`, otherTenant)
}

func TestInvoiceEmail_OtherTenantsSeeNothing(t *testing.T) {
	f := newPDFFlow(t)
	invoice := f.invoice("sales", "sent", f.customer("boss"))
	f.queue(invoice, "boss")
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, otherCompany, "Other", "Other")
	stranger := f.scope("boss", "tenant_admin")
	stranger.TenantID, stranger.CompanyID = otherTenant, otherCompany
	code, _ := f.call(stranger, "getInvoiceEmail", map[string]any{"invoice_id": invoice})
	require.Equal(t, http.StatusNotFound, code)
	code, _ = f.call(f.scope("staff", "employee"), "getInvoiceEmail", map[string]any{"invoice_id": invoice})
	require.Equal(t, http.StatusForbidden, code)
	require.NoError(t, f.deps.TxMgr.WithTx(tenant.WithScope(f.ctx, stranger), func(ctx context.Context, _ db.Tx) error {
		var seen int
		if err := db.TxFromContext(ctx).QueryRow(ctx, `SELECT count(*) FROM invoice_emails`).Scan(&seen); err != nil {
			return err
		}
		require.Zero(t, seen, "another tenant's rows are visible")
		return nil
	}))
}
