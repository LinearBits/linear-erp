//go:build integration

package http_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/commissions"
	commissionsservice "github.com/LinearBits/linear-erp/internal/modules/commissions/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// heldOutbox keeps the events of a write until a test delivers them, as often
// and in whatever order it likes.
type heldOutbox struct {
	mu     sync.Mutex
	events []events.Event
}

func (o *heldOutbox) Enqueue(_ context.Context, event events.Event) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, event)
	return nil
}

func (o *heldOutbox) take() []events.Event {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := o.events
	o.events = nil
	return out
}

// commissionFlow is a trading company whose salesperson earns commission.
type commissionFlow struct {
	*tradeFixture
	outbox         *heldOutbox
	bus            *events.Bus
	seller, bolt   string
	fns            http.Handler
	everyEventSeen []events.Event
	off            bool // the company switched commissions off
}

func newCommissionFlow(t *testing.T) *commissionFlow {
	t.Helper()
	f := &commissionFlow{outbox: &heldOutbox{}, bus: events.NewBus()}
	f.tradeFixture = newTradeFixture(t, "Commission", func(deps *pluginkit.ServiceDeps) {
		deps.Outbox, deps.PluginEnabled = f.outbox, appSwitch("commissions", &f.off)
	})
	module := commissions.NewModule(f.deps)
	module.RegisterRoutes(chi.NewRouter())
	svc := commissionsservice.New(f.deps)
	svc.RegisterSubscribers(f.bus)
	f.fns = residualFunctionHandler(t, f.tenantID, f.companyID, "commission", repository.NewPostgresEntityRepository(f.db), func(reg *functions.Registry) {
		commissionsservice.RegisterFunctions(reg, svc)
	})
	f.seller = f.create("Employee", map[string]any{"first_name": "Rana", "last_name": "Adel", "full_name": "Rana Adel"})
	f.bolt = f.product("bolt", 4, 500, nil)
	f.outbox.take()
	return f
}

// deliver hands the held events to commissions, shuffled and twice over.
func (f *commissionFlow) deliver() {
	f.t.Helper()
	batch := f.outbox.take()
	f.everyEventSeen = append(f.everyEventSeen, batch...)
	batch = append(batch, batch...)
	rand.Shuffle(len(batch), func(i, j int) { batch[i], batch[j] = batch[j], batch[i] })
	for _, event := range batch {
		ok, _ := f.bus.PublishSkipping(f.ctx, event, nil)
		require.True(f.t, ok, "%s of %s failed", event.Type, event.EntityID)
	}
	f.outbox.take()
}

func (f *commissionFlow) rule(row map[string]any) string {
	f.t.Helper()
	row["name"], row["status"] = "Sellers", "active"
	made, err := crud.Get("CommissionRule").Create(f.scope, row)
	f.must("commission rule", err)
	return conv.AsString(made["id"])
}

// invoice bills quantity bolts at 10.00 and issues it.
func (f *commissionFlow) invoice(quantity float64, extra map[string]any) string {
	f.t.Helper()
	row := map[string]any{"customer_id": f.customer, "invoice_type": "sales", "status": "draft", "sales_rep_id": f.seller, "items": []any{orderLine(f.bolt, quantity, 10)}}
	for k, v := range extra {
		row[k] = v
	}
	made, err := f.finance.Invoices().Create(f.scope, row)
	f.must("draft invoice", err)
	f.status(conv.AsString(made["id"]), "sent")
	return conv.AsString(made["id"])
}

func (f *commissionFlow) status(invoice, status string) {
	f.t.Helper()
	patch := map[string]any{"status": status}
	if status == "cancelled" {
		patch["void_reason"] = "a mistake"
	}
	_, err := f.finance.Invoices().Update(f.scope, invoice, patch)
	f.must(status, err)
}

func (f *commissionFlow) credit(invoice string, quantity float64) string {
	f.t.Helper()
	made, err := f.finance.Invoices().Create(f.scope, map[string]any{"customer_id": f.customer, "invoice_type": "credit_note", "status": "draft", "credited_invoice_id": invoice,
		"items": []any{orderLine(f.bolt, quantity, 10)}})
	f.must("credit note", err)
	f.status(conv.AsString(made["id"]), "sent")
	return conv.AsString(made["id"])
}

func (f *commissionFlow) receipt(invoice string, amount float64) string {
	f.t.Helper()
	made, err := f.finance.Payments().Create(f.scope, map[string]any{"reference_type": "invoice", "reference_id": invoice, "customer_id": f.customer, "payment_type": "receipt", "amount": amount,
		"payment_method": "bank_transfer", "status": "completed", "idempotency_key": uuid.NewString()})
	f.must("receipt", err)
	return conv.AsString(made["id"])
}

func (f *commissionFlow) returnReceipt(payment string) {
	f.t.Helper()
	_, err := f.finance.VoidPaymentAccounting(f.scope, financetypes.VoidPaymentAccountingRequest{PaymentID: payment, Reason: "bounced"})
	f.must("void the receipt", err)
}

type commissionLine struct {
	ID, Type, Status string
	Amount           float64
}

func (f *commissionFlow) entries(invoice string) []commissionLine {
	f.t.Helper()
	rows, err := f.db.Query(f.ctx, `SELECT id, entry_type, status, commission_amount::float8 FROM commission_entries WHERE tenant_id = $1::uuid AND invoice_id = $2 ORDER BY created_at, id`, f.tenantID, invoice)
	f.must("entries", err)
	defer rows.Close()
	var out []commissionLine
	for rows.Next() {
		var l commissionLine
		f.must("entry", rows.Scan(&l.ID, &l.Type, &l.Status, &l.Amount))
		out = append(out, l)
	}
	return out
}

// want checks an invoice's entries, written "type status amount".
func (f *commissionFlow) want(step, invoice string, want ...string) {
	f.t.Helper()
	f.deliver()
	got := []string{}
	for _, l := range f.entries(invoice) {
		got = append(got, fmt.Sprintf("%s %s %g", l.Type, l.Status, l.Amount))
	}
	slices.Sort(got)
	slices.Sort(want)
	require.Equal(f.t, append([]string{}, want...), got, step)
}

func (f *commissionFlow) act(function string, body map[string]any) map[string]any {
	f.t.Helper()
	return decodeFunctionData(f.t, doFunctionPostIT(f.t, f.fns, "/"+function, body), function)
}

// settle approves an invoice's open entries and, when paid, pays them out.
func (f *commissionFlow) settle(invoice string, paid bool) {
	f.t.Helper()
	var ids []string
	for _, l := range f.entries(invoice) {
		if l.Status == "pending" {
			ids = append(ids, l.ID)
		}
	}
	require.EqualValues(f.t, 0, f.act("approveCommissionEntries", map[string]any{"ids": ids})["failed"])
	if paid {
		require.EqualValues(f.t, 0, f.act("markCommissionEntriesPaid", map[string]any{"ids": ids, "payment_method": "bank"})["failed"])
	}
}

// owed is what the books say is owed in commission, and what it cost.
func (f *commissionFlow) owed() (payable, expense float64) {
	f.t.Helper()
	balance := func(code string) (v float64) {
		f.must("balance "+code, f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
			FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id AND j.tenant_id = l.tenant_id AND j.status IN ('posted', 'reversed')
			JOIN chart_of_accounts a ON a.id = l.account_id AND a.tenant_id = l.tenant_id
			WHERE l.tenant_id = $1 AND a.account_code = $2`, f.tenantID, code).Scan(&v))
		return v
	}
	payable, expense = 0-balance("2160"), balance("6050")
	return payable, expense
}

// TestInvoiceCommissionWhenIssued: an issued invoice earns once however often
// its events arrive; each credit note takes back its share, a cancelled credit
// note gives it back, and cancelling the invoice leaves nothing owed.
func TestInvoiceCommissionWhenIssued(t *testing.T) {
	f := newCommissionFlow(t)
	f.rule(map[string]any{"rate_percent": 5, "earn_on": "issued"})
	id := f.invoice(30, nil)
	f.want("issued", id, "invoice pending 15")
	var base, day, rep string
	f.must("entry", f.db.QueryRow(f.ctx, `SELECT commission_base::float8::text, earned_date::text, employee_id FROM commission_entries WHERE invoice_id = $1`, id).Scan(&base, &day, &rep))
	require.Equal(t, []string{"300", f.seller}, []string{base, rep})
	require.NotEmpty(t, day)

	first := f.credit(id, 10)
	f.want("a third credited", id, "invoice pending 15", "credit_clawback pending -5")
	f.settle(id, false)
	payable, expense := f.owed()
	require.Equal(t, []float64{10, 10}, []float64{payable, expense})
	f.credit(id, 20)
	f.want("all credited", id, "invoice approved 15", "credit_clawback approved -5", "credit_clawback pending -10")
	f.status(first, "cancelled")
	f.want("the first credit note cancelled", id, "invoice approved 15", "credit_clawback voided -5", "credit_clawback pending -10")

	for _, event := range f.everyEventSeen {
		f.must("keep", f.outbox.Enqueue(f.ctx, event))
	}
	f.want("every event of the day again", id, "invoice approved 15", "credit_clawback voided -5", "credit_clawback pending -10")

	gone := f.invoice(20, nil)
	f.want("another", gone, "invoice pending 10")
	f.settle(gone, false)
	f.status(gone, "cancelled")
	f.want("cancelled", gone, "invoice voided 10")
	payable, expense = f.owed()
	require.Equal(t, []float64{15, 15}, []float64{payable, expense})
}

// TestInvoiceCommissionWhenPaid: nothing for a part payment, the commission
// once it is paid in full, and what was paid out comes back when the payment
// does or a credit note follows.
func TestInvoiceCommissionWhenPaid(t *testing.T) {
	f := newCommissionFlow(t)
	f.rule(map[string]any{"rate_percent": 10, "sales_channel": "invoice", "earn_on": "paid"})
	id := f.invoice(20, nil)
	f.receipt(id, 50)
	f.want("part paid", id)
	last := f.receipt(id, 150)
	f.want("paid", id, "invoice pending 20")

	f.returnReceipt(last)
	f.want("the payment bounced", id, "invoice voided 20")
	last = f.receipt(id, 150)
	f.want("paid again", id, "invoice voided 20", "invoice pending 20")
	f.settle(id, true)

	note := f.credit(id, 5)
	f.want("credited after the payout", id, "invoice voided 20", "invoice paid 20", "credit_clawback pending -5")
	f.settle(id, true)
	f.status(note, "cancelled")
	f.want("that credit note cancelled", id, "invoice voided 20", "invoice paid 20", "credit_clawback paid -5", "void_clawback pending 5")

	f.returnReceipt(last)
	f.want("the payment bounced after the payout", id, "invoice voided 20", "invoice paid 20", "credit_clawback paid -5", "void_clawback voided 5", "void_clawback pending -15")
	f.settle(id, true)
	payable, expense := f.owed()
	require.Equal(t, []float64{0, 0}, []float64{payable, expense})
}

// TestInvoicesThatEarnNoCommission: one nobody sold, one brought over from the
// old books, one of a till sale (the sale earned), a draft, and any of them when
// no rule says invoices count.
func TestInvoicesThatEarnNoCommission(t *testing.T) {
	f := newCommissionFlow(t)
	rule := f.rule(map[string]any{"rate_percent": 5})
	id := f.invoice(30, nil)
	f.want("a rule that says nothing of invoices", id)
	_, err := crud.Get("CommissionRule").Update(f.scope, rule, map[string]any{"earn_on": "issued", "effective_from": time.Now().AddDate(0, 0, 3).Format(time.DateOnly)})
	f.must("rule", err)
	f.want("a rule not in force on its date", f.invoice(30, nil))
	_, err = crud.Get("CommissionRule").Update(f.scope, rule, map[string]any{"effective_from": nil})
	f.must("rule", err)

	f.want("nobody sold it", f.invoice(30, map[string]any{"sales_rep_id": nil}))
	draft, err := f.finance.Invoices().Create(f.scope, map[string]any{"customer_id": f.customer, "invoice_type": "sales", "status": "draft", "sales_rep_id": f.seller, "items": []any{orderLine(f.bolt, 1, 10)}})
	f.must("draft", err)
	f.want("a draft", conv.AsString(draft["id"]))

	books := uuid.NewString()
	_, err = f.db.Exec(f.ctx, `INSERT INTO opening_balances (id, tenant_id, company_id, cutover_date) VALUES ($1, $2, $3, current_date)`, books, f.tenantID, f.companyID)
	f.must("old books", err)
	for column, value := range map[string]any{"is_opening": true, "sale_id": f.tillSale()} {
		id := f.invoice(30, nil)
		_, err = f.db.Exec(f.ctx, `UPDATE invoices SET `+column+` = $2`+map[string]string{"is_opening": `, opening_balance_id = '` + books + `'`}[column]+` WHERE id = $1`, id, value)
		f.must(column, err)
		f.want(column, id)
	}
	_, err = crud.Get("CommissionRule").Create(f.scope, map[string]any{"name": "Invoices", "rate_percent": 5, "sales_channel": "invoice"})
	require.ErrorContains(t, err, "when an invoice earns")
}

func (f *commissionFlow) tillSale() string {
	f.t.Helper()
	register, session, sale := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'open')`, []any{register, f.tenantID, f.companyID}},
		{`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance, opened_at, closed_at) VALUES ($1, $2, $3, $4, $5, 'closed', 0, now() - interval '1 hour', now() + interval '1 hour')`, []any{session, f.tenantID, f.companyID, register, f.seller}},
		{`INSERT INTO sales (id, tenant_id, company_id, register_id, session_id, cashier_id, subtotal, total, status) VALUES ($1, $2, $3, $4, $5, $6, 20, 20, 'completed')`, []any{sale, f.tenantID, f.companyID, register, session, f.seller}},
	} {
		_, err := f.db.Exec(f.ctx, q.sql, q.args...)
		f.must("till sale", err)
	}
	return sale
}

// TestInvoiceCommissionVoidedByHandStaysVoided: a manager's decision outlives
// the invoice's later events.
func TestInvoiceCommissionVoidedByHandStaysVoided(t *testing.T) {
	f := newCommissionFlow(t)
	f.rule(map[string]any{"rate_percent": 5, "earn_on": "issued"})
	id := f.invoice(20, nil)
	f.credit(id, 10)
	f.want("issued and credited", id, "invoice pending 10", "credit_clawback pending -5")
	entry := f.entries(id)[slices.IndexFunc(f.entries(id), func(l commissionLine) bool { return l.Type == "invoice" })].ID
	require.EqualValues(t, 1, f.act("voidCommissionEntries", map[string]any{"ids": []string{entry}, "reason": "sold by the owner"})["succeeded"])
	f.receipt(id, 100)
	f.want("paid after the void", id, "invoice voided 10", "credit_clawback voided -5")
}

// TestInvoiceCommissionInAnotherCurrencyAndTwoAtOnce: commission is in the
// company's currency at the invoice's rate, and events handled at the same time
// write one entry, which no other tenant sees.
func TestInvoiceCommissionInAnotherCurrencyAndTwoAtOnce(t *testing.T) {
	f := newCommissionFlow(t)
	f.rule(map[string]any{"rate_percent": 5, "earn_on": "issued"})
	id := f.invoice(20, nil)
	_, err := f.db.Exec(f.ctx, `UPDATE invoices SET exchange_rate = 1.5 WHERE id = $1`, id)
	f.must("rate", err)
	batch := f.outbox.take()
	require.NotEmpty(t, batch)
	var wg sync.WaitGroup
	for range 4 {
		for _, event := range batch {
			wg.Go(func() { f.bus.PublishSkipping(f.ctx, event, nil) })
		}
	}
	wg.Wait()
	f.want("four at once", id, "invoice pending 15")

	pool := testutil.OpenIntegrationRLSDBPool(t, f.ctx)
	for tenantID, want := range map[string]int{f.tenantID: 1, uuid.NewString(): 0} {
		var n int
		scoped := tenant.WithScope(f.ctx, tenant.Scope{TenantID: tenantID, CompanyID: f.companyID, UserID: "u", Role: "admin"})
		require.NoError(t, pool.QueryRow(scoped, `SELECT count(*) FROM commission_entries WHERE invoice_id = $1`, id).Scan(&n))
		require.Equal(t, want, n)
	}
	entry := f.entries(id)[0].ID
	stranger := residualFunctionHandler(t, uuid.NewString(), f.companyID, "stranger", repository.NewPostgresEntityRepository(f.db), func(reg *functions.Registry) {
		commissionsservice.RegisterFunctions(reg, commissionsservice.New(f.deps))
	})
	rec := doFunctionPostIT(t, stranger, "/approveCommissionEntries", map[string]any{"ids": []string{entry}})
	require.True(t, rec.Code >= 400 || strings.Contains(rec.Body.String(), `"failed":1`), rec.Body.String())
	require.Equal(t, "pending", f.entries(id)[0].Status)
}
