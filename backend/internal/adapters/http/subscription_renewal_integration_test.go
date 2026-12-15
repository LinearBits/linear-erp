//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	subservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Subscription renewals against Postgres: activation schedules billing from
// the company-local today, the daily job issues exactly one journaled invoice
// per period however often (or concurrently) it runs, an invoice unpaid past
// the company's grace period makes the subscription overdue and stops
// renewals, and paying it returns the subscription to active.
func TestSubscriptionRenewalIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := "co-" + uuid.NewString()
	customerID := "cust-" + uuid.NewString()
	subID := "sub-" + uuid.NewString()
	t.Cleanup(func() { cleanupRenewalTenant(t, db, tenantID) })
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Renewal Tenant')`, []any{tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency, timezone, settings)
			VALUES ($1, $2::uuid, 'Renewal Co', 'EGP', 'Africa/Cairo', '{"currency":"EGP","subscription_grace_days":3}')`, []any{companyID, tenantID}},
		{`INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default)
			VALUES ($1, $2::uuid, $3, 'Renewal zero-tax zone', true)`, []any{"renewal-tax-zone-" + companyID, tenantID, companyID}},
		{`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Renewal Customer')`, []any{customerID, tenantID, companyID}},
		{`INSERT INTO customer_subscriptions (id, tenant_id, company_id, customer_id, customer_name, plan_name,
			subscription_number, billing_cycle, amount)
			VALUES ($1, $2::uuid, $3, $4, 'Renewal Customer', 'Gold', 'SUB-1', 'monthly', 150)`, []any{subID, tenantID, companyID, customerID}},
	} {
		if _, err := db.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1100", "Accounts Receivable", "asset", "accounts_receivable"},
		{"4000", "Subscription Revenue", "revenue", "sales_revenue"},
	})

	var status, currency string
	if err := db.QueryRow(ctx, `SELECT status, currency FROM customer_subscriptions WHERE id = $1`, subID).Scan(&status, &currency); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || currency != "EGP" {
		t.Fatalf("new subscription = %s/%s, want pending in the company base currency EGP", status, currency)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	financeDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: txMgr})
	financeDeps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	financeSvc := financeservice.NewService(financeDeps, finrepo.NewRepository(db))
	subDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db})
	crud.RegisterEntity("CustomerSubscription", "subscriptions", subDeps)
	subSvc := subservice.New(subDeps)
	fnReg := functions.NewRegistry()
	subservice.RegisterFunctions(fnReg, subSvc)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-renewal-user", Role: "tenant_admin"})
	dispatch := func(name string, payload map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		if _, err := fnReg.Dispatch(scoped, name, raw); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	y, m, d := now.In(cairo).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	dispatch("activateSubscription", map[string]any{"id": subID})
	var next time.Time
	if err := db.QueryRow(ctx, `SELECT status, next_billing_date FROM customer_subscriptions WHERE id = $1`, subID).Scan(&status, &next); err != nil {
		t.Fatal(err)
	}
	if status != "active" || !next.Equal(today) {
		t.Fatalf("activated = %s next %s, want active next %s (Cairo today)", status, next, today)
	}

	job := subservice.NewRenewalJob(db, txMgr, func() subservice.InvoiceCreator { return financeSvc.Invoices() }, nil).
		WithInvoiceReads(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
			return finrepo.NewDocumentsPort(db), nil
		})
	process := func(at time.Time) int {
		t.Helper()
		n, err := job.ProcessSubscription(ctx, subID, tenantID, companyID, at)
		if err != nil {
			t.Fatalf("process at %s: %v", at, err)
		}
		return n
	}

	// Two replicas racing, then two sequential daily runs: one invoice.
	var wg sync.WaitGroup
	issued := make([]int, 2)
	errs := make([]error, 2)
	for i := range issued {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			issued[i], errs[i] = job.ProcessSubscription(ctx, subID, tenantID, companyID, now)
		}(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || issued[0]+issued[1] != 1 {
		t.Fatalf("concurrent runs issued %v (errs %v), want exactly 1", issued, errs)
	}
	// RunDaily scans every tenant in the shared database, so its error can
	// report other tenants' subscriptions; this subscription's outcome is
	// asserted on its own invoices below.
	for i := 0; i < 2; i++ {
		if err := job.RunDaily(ctx); err != nil {
			t.Logf("RunDaily: %v", err)
		}
	}

	invoices := renewalInvoices(ctx, t, db, tenantID, companyID, subID)
	if len(invoices) != 1 {
		t.Fatalf("invoices = %+v, want exactly one", invoices)
	}
	first := invoices[0]
	if first.status != "sent" || first.total != 150 || first.currency != "EGP" || first.customerID != customerID ||
		!first.dueAt.Equal(today) || !strings.HasPrefix(first.number, "INV-") {
		t.Fatalf("renewal invoice = %+v, want sent 150 EGP due %s", first, today)
	}
	if n := renewalJournals(ctx, t, db, tenantID, companyID, first.id); n != 1 {
		t.Fatalf("journals for the renewal invoice = %d, want 1", n)
	}
	var start, end time.Time
	var lastInvoice string
	if err := db.QueryRow(ctx, `SELECT status, next_billing_date, current_period_start, current_period_end, last_invoice_id
		FROM customer_subscriptions WHERE id = $1`, subID).Scan(&status, &next, &start, &end, &lastInvoice); err != nil {
		t.Fatal(err)
	}
	wantNext := today.AddDate(0, 1, 0)
	if today.Day() > 28 {
		wantNext = next // month-end clamping is covered by the unit tests
	}
	if status != "active" || !start.Equal(today) || !next.Equal(wantNext) || !end.Equal(next.AddDate(0, 0, -1)) || lastInvoice != first.id {
		t.Fatalf("after renewal: %s period %s–%s next %s last %s", status, start, end, next, lastInvoice)
	}

	// Still within the 3 grace days: active. One day more: overdue.
	if n := process(now.AddDate(0, 0, 3)); n != 0 {
		t.Fatalf("issued %d inside the grace period", n)
	}
	assertSubscriptionStatus(ctx, t, db, subID, "active")
	process(now.AddDate(0, 0, 4))
	assertSubscriptionStatus(ctx, t, db, subID, "overdue")

	// Overdue subscriptions are not renewed, even when the next period is due.
	afterNext := time.Date(next.Year(), next.Month(), next.Day(), 12, 0, 0, 0, cairo)
	if n := process(afterNext); n != 0 {
		t.Fatalf("overdue subscription issued %d invoices", n)
	}
	assertSubscriptionStatus(ctx, t, db, subID, "overdue")

	// Paying the invoice returns it to active and bills the due period.
	if _, err := db.Exec(ctx, `UPDATE invoices SET status = 'paid', amount_paid = total, balance_due = 0 WHERE id = $1`, first.id); err != nil {
		t.Fatal(err)
	}
	if n := process(afterNext); n != 1 {
		t.Fatalf("recovered subscription issued %d invoices, want 1", n)
	}
	assertSubscriptionStatus(ctx, t, db, subID, "active")
	if n := process(afterNext); n != 0 {
		t.Fatalf("rerun issued %d invoices, want 0", n)
	}

	// Cancel stops renewals.
	dispatch("cancelSubscription", map[string]any{"id": subID, "reason": "done"})
	if n := process(afterNext.AddDate(0, 2, 0)); n != 0 {
		t.Fatalf("cancelled subscription issued %d invoices", n)
	}
	assertSubscriptionStatus(ctx, t, db, subID, "cancelled")
	if got := len(renewalInvoices(ctx, t, db, tenantID, companyID, subID)); got != 2 {
		t.Fatalf("total renewal invoices = %d, want 2", got)
	}
}

type renewalInvoice struct {
	id, number, status, currency, customerID string
	total                                    float64
	dueAt                                    time.Time
}

func renewalInvoices(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, subID string) []renewalInvoice {
	t.Helper()
	rows, err := db.Query(ctx, `SELECT id, invoice_number, status, COALESCE(currency, ''), customer_id, total::float8, due_at
		FROM invoices WHERE tenant_id = $1::uuid AND company_id = $2 AND subscription_id = $3 AND deleted_at IS NULL
		ORDER BY invoice_number`, tenantID, companyID, subID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []renewalInvoice
	for rows.Next() {
		var inv renewalInvoice
		if err := rows.Scan(&inv.id, &inv.number, &inv.status, &inv.currency, &inv.customerID, &inv.total, &inv.dueAt); err != nil {
			t.Fatal(err)
		}
		inv.dueAt = inv.dueAt.UTC()
		out = append(out, inv)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func renewalJournals(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, invoiceID string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM journals
		WHERE tenant_id = $1::uuid AND company_id = $2 AND reference_type = 'invoice' AND reference_id = $3
		  AND deleted_at IS NULL AND status = 'posted'`, tenantID, companyID, invoiceID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func assertSubscriptionStatus(ctx context.Context, t *testing.T, db *pgxpool.Pool, subID, want string) {
	t.Helper()
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM customer_subscriptions WHERE id = $1`, subID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != want {
		t.Fatalf("subscription status = %s, want %s", status, want)
	}
}

func cleanupRenewalTenant(t *testing.T, db *pgxpool.Pool, tenantID string) {
	t.Helper()
	c := context.Background()
	if err := testutil.DeleteLedger(c, db, "tenant_id = $1::uuid", tenantID); err != nil {
		t.Errorf("clean ledger: %v", err)
	}
	for _, stmt := range []string{
		`DELETE FROM entity_revisions WHERE tenant_id = $1::uuid`,
		`DELETE FROM invoices WHERE tenant_id = $1::uuid`,
		`DELETE FROM customer_subscriptions WHERE tenant_id = $1::uuid`,
		`DELETE FROM customers WHERE tenant_id = $1::uuid`,
		`DELETE FROM tax_zones WHERE tenant_id = $1::uuid`,
		`DELETE FROM posting_accounts WHERE tenant_id = $1::uuid`,
		`DELETE FROM chart_of_accounts WHERE tenant_id = $1::uuid`,
		`DELETE FROM document_sequences WHERE tenant_id = $1::uuid`,
		`DELETE FROM companies WHERE tenant_id = $1::uuid`,
		`DELETE FROM tenants WHERE id = $1::uuid`,
	} {
		_, _ = db.Exec(c, stmt, tenantID)
	}
}
