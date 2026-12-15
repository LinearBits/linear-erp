//go:build integration

package http_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	subscriptionsservice "github.com/LinearBits/linear-erp/internal/modules/subscriptions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestSubscriptionRevenueRecognition renews an annual subscription on a plan
// that spreads its revenue, against the real schema: the renewal invoice
// credits deferred revenue, the recognition job moves a twelfth into revenue
// at each month end (once, however often it runs), and voiding the invoice
// cancels the months to come and reverses those recognised.
func TestSubscriptionRevenueRecognition(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Revenue Tenant", "Revenue Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"revenue_schedule_lines", "invoice_allocations", "transaction_ledgers", "journals", "invoices",
			"customer_subscriptions", "subscription_plans", "customers", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	registerIntegrationCorePorts(deps)

	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-accountant", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.005 }
	_, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	deferredID, err := fin.PostingAccount(actx, tenantID, companyID, "deferred_revenue")
	must("deferred revenue account", err)
	revenueID, err := fin.PostingAccount(actx, tenantID, companyID, "sales_revenue")
	must("sales revenue account", err)
	if deferredID == "" || revenueID == "" {
		t.Fatalf("posting profile: deferred %q, revenue %q", deferredID, revenueID)
	}

	customerID, planID, subscriptionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err = crudPort.Create(actx, "Customer", map[string]any{"id": customerID, "tenant_id": tenantID, "company_id": companyID, "full_name": "Annual Customer"})
	must("create customer", err)
	_, err = db.Exec(ctx, `INSERT INTO subscription_plans (id, tenant_id, company_id, name, status, price_yearly, currency, revenue_recognition)
		VALUES ($1, $2, $3, 'Annual', 'active', 1200, 'USD', 'deferred')`, planID, tenantID, companyID)
	must("create plan", err)
	_, err = db.Exec(ctx, `INSERT INTO customer_subscriptions (id, tenant_id, company_id, status, billing_cycle, amount, currency,
		customer_id, plan_id, plan_name, next_billing_date)
		VALUES ($1, $2, $3, 'active', 'annually', 1200, 'USD', $4, $5, 'Annual', '2027-01-01')`, subscriptionID, tenantID, companyID, customerID, planID)
	must("create subscription", err)

	renewals := subscriptionsservice.NewRenewalJob(db, typedrepo.NewTxManager(db),
		func() subscriptionsservice.InvoiceCreator { return fin.Invoices() }, nil)
	issued, err := renewals.ProcessSubscription(ctx, subscriptionID, tenantID, companyID, time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC))
	must("renew", err)
	if issued != 1 {
		t.Fatalf("renewal issued %d invoices, want 1", issued)
	}
	var invoiceID, mode, start, end string
	must("renewal invoice", db.QueryRow(ctx, `SELECT i.id, COALESCE(i.revenue_recognition, ''), COALESCE(i.service_period_start::text, ''),
		COALESCE(i.service_period_end::text, '')
		FROM customer_subscriptions s JOIN invoices i ON i.id = s.last_invoice_id WHERE s.id = $1`, subscriptionID).Scan(&invoiceID, &mode, &start, &end))
	if mode != "deferred" || start != "2027-01-01" || end != "2027-12-31" {
		t.Fatalf("renewal invoice recognition %q over %s..%s", mode, start, end)
	}

	// net is what a journal moved: credits less debits, per account.
	net := func(where string, args ...any) map[string]float64 {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT l.account_id, SUM(l.credit - l.debit)::float8
			FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
			WHERE j.tenant_id = $1 AND `+where+` GROUP BY l.account_id`, append([]any{tenantID}, args...)...)
		must("journal lines", err)
		defer rows.Close()
		out := map[string]float64{}
		for rows.Next() {
			var account string
			var amount float64
			must("scan line", rows.Scan(&account, &amount))
			out[account] = amount
		}
		must("journal lines", rows.Err())
		return out
	}
	invoiceLines := net(`j.dedupe_key = 'invoice:' || $2`, invoiceID)
	if !near(invoiceLines[deferredID], 1200) || invoiceLines[revenueID] != 0 {
		t.Fatalf("renewal journal = %v, want 1200 credited to deferred revenue (%s), none to revenue (%s)", invoiceLines, deferredID, revenueID)
	}

	statusTotals := func() (map[string]int, float64) {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT status, amount::float8 FROM revenue_schedule_lines WHERE tenant_id = $1 AND invoice_id = $2`, tenantID, invoiceID)
		must("schedule", err)
		defer rows.Close()
		counts, sum := map[string]int{}, 0.0
		for rows.Next() {
			var status string
			var amount float64
			must("scan schedule", rows.Scan(&status, &amount))
			counts[status]++
			sum += amount
		}
		must("schedule", rows.Err())
		return counts, sum
	}
	if counts, sum := statusTotals(); counts["pending"] != 12 || !near(sum, 1200) {
		t.Fatalf("schedule = %v summing %v, want 12 pending months summing 1200", counts, sum)
	}

	recognition := financeservice.NewRevenueRecognitionJob(db, fin, nil)
	recognisedRevenue := func() float64 {
		return net(`j.reference_id = $2 AND j.journal_type IN ('revenue_recognition', 'reversal')`, invoiceID)[revenueID]
	}
	for month, run := range []time.Time{
		time.Date(2027, 1, 31, 3, 0, 0, 0, time.UTC),
		time.Date(2027, 1, 31, 4, 0, 0, 0, time.UTC), // a rerun recognises nothing more
		time.Date(2027, 2, 28, 3, 0, 0, 0, time.UTC),
	} {
		must("recognition job", recognition.RunAt(ctx, run))
		want := map[int]float64{0: 100, 1: 100, 2: 200}[month]
		if got := recognisedRevenue(); !near(got, want) {
			t.Fatalf("run %d (%s): revenue recognised %v, want %v", month, run.Format(time.DateOnly), got, want)
		}
	}
	if counts, _ := statusTotals(); counts["recognized"] != 2 || counts["pending"] != 10 {
		t.Fatalf("schedule after February = %v", counts)
	}
	schedule, err := fin.GetRevenueSchedule(actx, financetypes.GetRevenueScheduleRequest{SubscriptionID: subscriptionID})
	must("read schedule", err)
	if !near(schedule.Recognized, 200) || !near(schedule.Deferred, 1000) || len(schedule.Lines) != 12 {
		t.Fatalf("schedule read = recognised %v deferred %v, %d lines", schedule.Recognized, schedule.Deferred, len(schedule.Lines))
	}

	_, err = fin.Invoices().Update(actx, invoiceID, map[string]any{"status": "voided"})
	must("void invoice", err)
	if counts, _ := statusTotals(); counts["reversed"] != 2 || counts["cancelled"] != 10 || counts["pending"] != 0 {
		t.Fatalf("schedule after the void = %v, want 2 reversed and 10 cancelled", counts)
	}
	if got := recognisedRevenue(); !near(got, 0) {
		t.Fatalf("revenue left after the void: %v", got)
	}
	all := net(`j.reference_id = $2`, invoiceID)
	if !near(all[deferredID], 0) || !near(all[revenueID], 0) {
		t.Fatalf("balances after the void = %v, want deferred revenue and revenue back to zero", all)
	}
	must("recognition job after void", recognition.RunAt(ctx, time.Date(2027, 12, 31, 3, 0, 0, 0, time.UTC)))
	if got := recognisedRevenue(); !near(got, 0) {
		t.Fatalf("a voided invoice's months were recognised: %v", got)
	}
}
