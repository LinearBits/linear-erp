//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	_ "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// recurringFlow is a company that repeats invoices, with a clock to move.
type recurringFlow struct {
	*pdfFlow
	clock     *pluginkit.FixedClock
	recurring *salesservice.RecurringInvoices
	entities  http.Handler
}

func newRecurringFlow(t *testing.T) *recurringFlow {
	t.Helper()
	f := &recurringFlow{pdfFlow: newPDFFlow(t), clock: &pluginkit.FixedClock{Fixed: time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC)}}
	seedSaleJournalChart(f.ctx, t, f.owner, f.tenantID, f.company, []saleJournalAccount{
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"4000", "Sales Revenue", "revenue", "sales_revenue"},
	})
	f.exec(`UPDATE companies SET timezone = 'UTC' WHERE id = $1`, f.company)
	f.deps.Clock = f.clock
	f.deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(f.owner))
	crud.Register("Invoice", financeservice.NewService(f.deps, financerepo.NewRepository(f.deps.DB)).Invoices())
	crud.RegisterEntity("Notification", "system", f.deps)
	f.recurring = salesservice.NewRecurringInvoices(f.deps)
	crud.Register(salestypes.EntityRecurringInvoice, f.recurring.CRUD())
	registered := functions.NewRegistry()
	salesservice.RegisterRecurringInvoiceFunctions(registered, f.recurring)
	repo, auth := repository.NewPostgresEntityRepository(f.deps.DB), authztest.RealAuthorizationPort()
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: registered, Authz: auth})
	require.NoError(t, err)
	f.fns = handler.Routes()
	f.entities = adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), typedrepo.NewTxManager(f.deps.DB), nil, outbox.NewPostgresOutbox(f.deps.DB), auth).Routes()
	return f
}

func (f *recurringFlow) on(day string) {
	at, err := time.Parse(time.DateOnly, day)
	require.NoError(f.t, err)
	f.clock.Fixed = at.Add(9 * time.Hour)
}

// run is a turn of the job, for this company's tenant alone.
func (f *recurringFlow) run() {
	f.t.Helper()
	require.NoError(f.t, f.recurring.MakeDueInvoices(f.ctx, f.deps.DB, func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID }))
}

func (f *recurringFlow) send(sc tenant.Scope, method, path string, body map[string]any) (int, map[string]any) {
	f.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(f.t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.entities.ServeHTTP(rec, req.WithContext(f.as(sc)))
	var out struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Data == nil {
		out.Data = map[string]any{"body": rec.Body.String()}
	}
	return rec.Code, out.Data
}

func (f *recurringFlow) add(sc tenant.Scope, body map[string]any) string {
	f.t.Helper()
	code, out := f.send(sc, http.MethodPost, "/RecurringInvoice", body)
	require.Contains(f.t, []int{http.StatusOK, http.StatusCreated}, code, out)
	return out["id"].(string)
}

func (f *recurringFlow) rent(customer, next string, more map[string]any) map[string]any {
	body := map[string]any{
		"name": "Rent", "customer_id": customer, "frequency": "monthly", "next_date": next, "currency": "EGP",
		"items": []map[string]any{{"description": "Office rent", "quantity": 1, "unit_price": 1000}},
	}
	for k, v := range more {
		body[k] = v
	}
	return body
}

type madeInvoice struct {
	ID, Number, Status, Date, Due, Owner string
	Total                                float64
}

func (f *recurringFlow) made(recurring string) (out []madeInvoice) {
	f.t.Helper()
	rows, err := f.owner.Query(f.ctx, `SELECT i.id, COALESCE(i.invoice_number, ''), i.status, i.invoice_date::date::text, COALESCE(i.due_at::date::text, ''), COALESCE(i.created_by_id, ''), i.total::float8
		FROM recurring_invoice_runs r JOIN invoices i ON i.id = r.invoice_id WHERE r.recurring_invoice_id = $1 ORDER BY r.period`, recurring)
	require.NoError(f.t, err)
	defer rows.Close()
	for rows.Next() {
		var m madeInvoice
		require.NoError(f.t, rows.Scan(&m.ID, &m.Number, &m.Status, &m.Date, &m.Due, &m.Owner, &m.Total))
		out = append(out, m)
	}
	return out
}

func (f *recurringFlow) row(id string) (status, next, problem string) {
	f.t.Helper()
	require.NoError(f.t, f.owner.QueryRow(f.ctx, `SELECT status, next_date::text, COALESCE(problem, '') FROM recurring_invoices WHERE id = $1`, id).Scan(&status, &next, &problem))
	return status, next, problem
}

func (f *recurringFlow) invoices() (n int) {
	f.t.Helper()
	require.NoError(f.t, f.owner.QueryRow(f.ctx, `SELECT count(*) FROM invoices WHERE tenant_id = $1::uuid`, f.tenantID).Scan(&n))
	return n
}

// An invoice made recurring bills the same again on each of its dates, once
// however often and by however many servers the job runs, keeps to the end of
// the month, emails each invoice once and ends after its last date.
func TestRecurringInvoice_BillsEachDateOnce(t *testing.T) {
	f := newRecurringFlow(t)
	manager := f.scope("boss", "manager")
	source := f.invoice("sales", "sent", f.customer("boss"))
	seller := uuid.NewString()
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Tea Seller')`, seller, f.tenantID, f.company)
	f.exec(`UPDATE invoices SET payment_terms = 'net_15', sales_rep_id = $2 WHERE id = $1`, source, seller)
	ask := map[string]any{
		"invoice_id": source, "name": "Tea service", "frequency": "monthly", "next_date": "2027-01-31", "end_date": "2027-04-30", "auto_email": true,
	}
	code, out := f.call(manager, "makeInvoiceRecurring", ask)
	require.Equal(t, http.StatusOK, code, out)
	id := out["id"].(string)
	if code, out = f.call(manager, "makeInvoiceRecurring", ask); code != http.StatusConflict {
		t.Fatalf("the second click: %d %v", code, out)
	}

	f.run()
	require.Empty(t, f.made(id), "billed before its date")
	f.on("2027-01-31")
	require.NoError(t, f.recurring.MakeDueInvoices(f.ctx, f.deps.DB, func(ctx context.Context, tenantID, app string) bool {
		return tenantID == f.tenantID && (app != "finance" || tenant.FromContext(ctx).CompanyID != f.company)
	}))
	require.Empty(t, f.made(id), "billed in a company that switched finance off")
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// One of them wins; the others find it done or are turned away.
			_ = f.recurring.MakeDueInvoices(f.ctx, f.deps.DB, func(_ context.Context, tenantID, _ string) bool { return tenantID == f.tenantID })
		}()
	}
	wg.Wait()
	f.run()
	require.Empty(t, f.mail.all(), "an email left before the invoice was saved")
	first := f.made(id)
	require.Len(t, first, 1)
	require.Equal(t, 2, f.invoices(), "an invoice without its record")
	require.Equal(t, madeInvoice{ID: first[0].ID, Number: first[0].Number, Status: "sent", Date: "2027-01-31", Due: "2027-02-15", Owner: "boss", Total: first[0].Total}, first[0])
	require.NotEmpty(t, first[0].Number)
	var soldBy string
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT COALESCE(sales_rep_id, '') FROM invoices WHERE id = $1`, first[0].ID).Scan(&soldBy))
	require.Equal(t, seller, soldBy, "who sold the invoice that repeats earns the next one")
	require.GreaterOrEqual(t, first[0].Total, 100.0)
	require.NotNil(t, saleJournalNet(f.ctx, t, f.owner, f.tenantID, f.company, "invoice:"+first[0].ID), "it is not in the books")
	f.runQueue()
	f.runQueue()
	require.Len(t, f.mail.all(), 1)

	status, next, problem := f.row(id)
	require.Equal(t, []string{"active", "2027-02-28", ""}, []string{status, next, problem})
	// The server was off over March: each missed date is billed, on the day it
	// is made.
	f.on("2027-04-02")
	f.run()
	made := f.made(id)
	require.Len(t, made, 3)
	require.Equal(t, "2027-04-02", made[2].Date)
	_, next, _ = f.row(id)
	require.Equal(t, "2027-04-30", next, "it lost the end of the month")
	f.on("2027-04-30")
	f.run()
	status, _, _ = f.row(id)
	require.Equal(t, "ended", status)
	f.on("2027-06-30")
	f.run()
	require.Len(t, f.made(id), 4)
	f.runQueue()
	require.Len(t, f.mail.all(), 4)

	code, out = f.send(manager, http.MethodPut, "/RecurringInvoice/"+id, map[string]any{"status": "active"})
	require.GreaterOrEqual(t, code, 400, "an ended one was revived: %v", out)
	// The invoice may be repeated again once its schedule has ended.
	ask["next_date"], ask["end_date"], ask["auto_email"] = "2027-07-01", "", false
	code, out = f.call(manager, "makeInvoiceRecurring", ask)
	require.Equal(t, http.StatusOK, code, out)
}

// Drafts wait for a person; an invoice that is refused says why, once to
// whoever set it up, and is made when what was wrong is put right.
func TestRecurringInvoice_DraftsAndRefusals(t *testing.T) {
	f := newRecurringFlow(t)
	manager := f.scope("boss", "manager")
	customer := f.customer("boss")
	drafts := f.add(manager, f.rent(customer, "2027-01-20", map[string]any{"auto_issue": false}))
	f.run()
	made := f.made(drafts)
	require.Len(t, made, 1)
	require.Equal(t, "draft", made[0].Status)
	require.Empty(t, made[0].Number)

	issued := f.add(manager, f.rent(customer, "2027-01-20", nil))
	f.exec(`UPDATE customers SET status = 'blocked' WHERE id = $1`, customer)
	f.run()
	f.run()
	require.Empty(t, f.made(issued))
	status, next, problem := f.row(issued)
	require.Equal(t, []string{"active", "2027-01-20"}, []string{status, next})
	require.Contains(t, problem, "blocked")
	notices := f.notices()
	require.Len(t, notices, 1)
	require.Contains(t, notices[0], "Recurring invoice Rent was not made")
	require.Equal(t, 1, f.invoices(), "a refused invoice was left behind")

	f.exec(`UPDATE customers SET status = 'active' WHERE id = $1`, customer)
	f.on("2027-01-22")
	f.run()
	require.Len(t, f.made(issued), 1)
	_, next, problem = f.row(issued)
	require.Equal(t, []string{"2027-02-20", ""}, []string{next, problem})
}

func TestRecurringInvoice_PauseResumeAndChange(t *testing.T) {
	f := newRecurringFlow(t)
	manager := f.scope("boss", "manager")
	customer := f.customer("boss")
	id := f.add(manager, f.rent(customer, "2027-01-31", nil))
	save := func(body map[string]any) (int, map[string]any) {
		f.t.Helper()
		return f.send(manager, http.MethodPut, "/RecurringInvoice/"+id, body)
	}
	code, out := save(map[string]any{"status": "paused"})
	require.Equal(t, http.StatusOK, code, out)
	f.on("2027-03-10")
	f.run()
	require.Empty(t, f.made(id), "billed while paused")
	code, out = save(map[string]any{"status": "active"})
	require.Equal(t, http.StatusOK, code, out)
	_, next, _ := f.row(id)
	require.Equal(t, "2027-03-31", next, "the paused months are not billed")
	f.run()
	require.Empty(t, f.made(id))

	for name, body := range map[string]map[string]any{
		"a date in the past":        {"next_date": "2027-03-01"},
		"an end before it starts":   {"end_date": "2027-03-30"},
		"no lines":                  {"items": []any{}},
		"a line for nothing":        {"items": []map[string]any{{"quantity": 1, "unit_price": 5}}},
		"a line of none":            {"items": []map[string]any{{"description": "x", "quantity": 0, "unit_price": 5}}},
		"a price below zero":        {"items": []map[string]any{{"description": "x", "quantity": 1, "unit_price": -5}}},
		"every blue moon":           {"frequency": "daily"},
		"no name":                   {"name": " "},
		"emailing drafts":           {"auto_issue": false, "auto_email": true},
		"terms nobody knows":        {"payment_terms": "someday"},
		"another company's payer":   {"customer_id": uuid.NewString()},
		"a status it does not have": {"status": "archived"},
	} {
		if code, out := save(body); code < 400 || code >= 500 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	// What the server keeps is not taken from a save.
	if code, _ = save(map[string]any{"last_invoice_id": "x"}); code < 400 {
		var last *string
		require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT last_invoice_id FROM recurring_invoices WHERE id = $1`, id).Scan(&last))
		require.Nil(t, last)
	}
	code, out = save(map[string]any{"items": []map[string]any{{"description": "Office rent", "quantity": 1, "unit_price": 1100}}, "frequency": "weekly"})
	require.Equal(t, http.StatusOK, code, out)
	f.on("2027-03-31")
	f.run()
	_, next, _ = f.row(id)
	require.Equal(t, "2027-04-07", next)
	require.GreaterOrEqual(t, f.made(id)[0].Total, 1100.0)

	code, out = save(map[string]any{"status": "ended"})
	require.Equal(t, http.StatusOK, code, out)
	code, out = f.send(f.scope("boss", "company_admin"), http.MethodDelete, "/RecurringInvoice/"+id, nil)
	require.Less(t, code, 300, out)
	f.on("2027-05-31")
	f.run()
	require.Len(t, f.made(id), 1)
}

func TestRecurringInvoice_OnlyForWhoMaySeeInvoices(t *testing.T) {
	f := newRecurringFlow(t)
	customer := f.customer("rep-1")
	rep, colleague := f.scope("rep-1", "sales_rep"), f.scope("rep-2", "sales_rep")
	id := f.add(rep, f.rent(customer, "2027-01-20", nil))
	source := f.invoice("sales", "sent", customer)
	f.exec(`UPDATE invoices SET created_by_id = 'rep-1' WHERE id = $1`, source)

	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.owner, otherTenant, otherCompany, "Other", "Other")
	stranger := f.scope("boss", "tenant_admin")
	stranger.TenantID, stranger.CompanyID = otherTenant, otherCompany
	path := "/RecurringInvoice/" + id
	code, out := f.send(rep, http.MethodGet, path, nil)
	require.Equal(t, http.StatusOK, code, out)
	for who, sc := range map[string]tenant.Scope{"another rep": colleague, "another tenant": stranger, "staff": f.scope("staff", "employee")} {
		if code, _ := f.send(sc, http.MethodGet, path, nil); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Errorf("%s reads it: %d", who, code)
		}
		if code, _ := f.send(sc, http.MethodPut, path, map[string]any{"name": "Mine"}); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Errorf("%s changes it: %d", who, code)
		}
		if code, _ := f.call(sc, "makeInvoiceRecurring", map[string]any{"invoice_id": source, "frequency": "monthly", "next_date": "2027-02-01"}); code != http.StatusNotFound && code != http.StatusForbidden {
			t.Errorf("%s repeats the invoice: %d", who, code)
		}
	}
	f.run()
	require.Equal(t, "rep-1", f.made(id)[0].Owner, "the rep cannot see the invoice it made")
	require.NoError(t, f.deps.TxMgr.WithTx(tenant.WithScope(f.ctx, stranger), func(ctx context.Context, _ db.Tx) error {
		for _, table := range []string{"recurring_invoices", "recurring_invoice_runs"} {
			var seen int
			if err := db.TxFromContext(ctx).QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&seen); err != nil {
				return err
			}
			require.Zero(t, seen, "another tenant's %s are visible", table)
		}
		return nil
	}))
}

// A schedule moved back to a day it already billed is refused when it is
// saved: that day is never billed twice, and the job would fail on it forever.
func TestRecurringInvoice_IsNotMovedBackToABilledDay(t *testing.T) {
	f := newRecurringFlow(t)
	manager := f.scope("boss", "manager")
	id := f.add(manager, f.rent(f.customer("boss"), "2027-01-20", nil))
	f.run()
	require.Len(t, f.made(id), 1)
	code, out := f.send(manager, http.MethodPut, "/RecurringInvoice/"+id, map[string]any{"next_date": "2027-01-20"})
	require.Equal(t, http.StatusConflict, code, out)
	require.Contains(t, fmt.Sprint(out), "already")
	f.run()
	require.Len(t, f.made(id), 1)
	_, next, problem := f.row(id)
	require.Equal(t, []string{"2027-02-20", ""}, []string{next, problem})
	code, out = f.send(manager, http.MethodPut, "/RecurringInvoice/"+id, map[string]any{"next_date": "2027-01-21"})
	require.Equal(t, http.StatusOK, code, out)
	f.on("2027-01-21")
	f.run()
	require.Len(t, f.made(id), 2)
}

// What repeats an invoice that was booked to a cost center by hand is booked
// there too, unless that cost center has been closed since.
func TestRecurringInvoice_KeepsTheCostCenter(t *testing.T) {
	f := newRecurringFlow(t)
	crud.RegisterEntity("CostCenter", "finance", f.deps)
	manager := f.scope("boss", "manager")
	center := uuid.NewString()
	f.exec(`INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, 'FAIR', 'The fair', 'project', 'active')`, center, f.tenantID, f.company)
	t.Cleanup(func() {
		_, _ = f.owner.Exec(context.Background(), `DELETE FROM cost_centers WHERE tenant_id = $1`, f.tenantID)
	})
	source := f.invoice("sales", "draft", f.customer("boss"))
	f.exec(`UPDATE invoices SET cost_center_id = $2 WHERE id = $1`, source, center)
	code, out := f.call(manager, "makeInvoiceRecurring", map[string]any{"invoice_id": source, "name": "Stand", "frequency": "monthly", "next_date": "2027-01-20"})
	require.Equal(t, http.StatusOK, code, out)
	id := out["id"].(string)
	booked := func() (out []string) {
		t.Helper()
		for _, m := range f.made(id) {
			var on string
			require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT COALESCE(cost_center_id, '') FROM invoices WHERE id = $1`, m.ID).Scan(&on))
			out = append(out, on)
		}
		return out
	}
	f.run()
	require.Equal(t, []string{center}, booked())
	f.exec(`UPDATE cost_centers SET status = 'inactive' WHERE id = $1`, center)
	f.on("2027-02-20")
	f.run()
	_, _, problem := f.row(id)
	require.Empty(t, problem)
	require.Equal(t, []string{center, ""}, booked())
}

// What repeats an invoice whose revenue is earned over its service period bills
// the next period, and earns it over that one.
func TestRecurringInvoice_SpreadsTheNextServicePeriod(t *testing.T) {
	f := newRecurringFlow(t)
	seedSaleJournalChart(f.ctx, t, f.owner, f.tenantID, f.company, []saleJournalAccount{{"2300", "Deferred revenue", "liability", "deferred_revenue"}})
	manager := f.scope("boss", "manager")
	source := f.invoice("sales", "draft", f.customer("boss"))
	f.exec(`UPDATE invoices SET invoice_date = '2026-02-10', revenue_recognition = 'deferred', service_period_start = '2026-02-01', service_period_end = '2027-01-31' WHERE id = $1`, source)
	code, out := f.call(manager, "makeInvoiceRecurring", map[string]any{"invoice_id": source, "name": "Support", "frequency": "yearly", "next_date": "2027-01-20"})
	require.Equal(t, http.StatusOK, code, out)
	id := out["id"].(string)
	f.run()
	_, _, problem := f.row(id)
	require.Empty(t, problem)
	made := f.made(id)
	require.Len(t, made, 1)
	var mode, from, to string
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT COALESCE(revenue_recognition, ''), COALESCE(service_period_start::date::text, ''), COALESCE(service_period_end::date::text, '') FROM invoices WHERE id = $1`, made[0].ID).Scan(&mode, &from, &to))
	require.Equal(t, []string{"deferred", "2027-02-01", "2028-01-31"}, []string{mode, from, to})
	var months int
	var spread, booked float64
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT count(*), COALESCE(SUM(amount), 0)::float8 FROM revenue_schedule_lines WHERE invoice_id = $1`, made[0].ID).Scan(&months, &spread))
	require.NoError(t, f.owner.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.credit - l.debit), 0)::float8 FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.tenant_id = $1 AND a.account_code = '2300'`, f.tenantID).Scan(&booked))
	require.Equal(t, []any{12, made[0].Total}, []any{months, spread})
	require.Equal(t, spread, booked)
}
