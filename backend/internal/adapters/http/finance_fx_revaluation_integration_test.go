//go:build integration

package http_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestFXRevaluation revalues an open EUR invoice of a USD company at month
// end: the receivable and an exchange gain move by the rate change, the entry
// reverses the next day, a second run posts nothing, closing the period
// revalues it again at its end (and once more, by the difference, after it is
// reopened and posted to), and a rate older than the company's limit is refused.
func TestFXRevaluation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "FX Tenant", "FX Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"invoice_allocations", "transaction_ledgers", "journals", "payments", "invoices", "customers", "exchange_rates", "fiscal_periods", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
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
	_, err = db.Exec(ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES
		($1, $3::uuid, $4, 'EUR', 'USD', 1.10, '2026-01-05'),
		($2, $3::uuid, $4, 'EUR', 'USD', 1.20, '2026-01-31')`, uuid.NewString(), uuid.NewString(), tenantID, companyID)
	must("rates", err)

	customer, err := crudPort.Create(actx, "Customer", map[string]any{"id": uuid.NewString(), "tenant_id": tenantID, "company_id": companyID, "full_name": "Euro Customer"})
	must("customer", err)
	inv, err := fin.Invoices().Create(actx, map[string]any{
		"customer_id": crud.Stringify(customer["id"]), "status": "sent", "invoice_date": "2026-01-10", "currency": "EUR",
		"items": []any{map[string]any{"description": "Consulting", "quantity": 1, "unit_price": 1000}},
	})
	must("issue EUR invoice", err)
	inv, err = crudPort.Get(actx, "Invoice", crud.Stringify(inv["id"]))
	must("read invoice", err)
	total := conv.ToFloat64(inv["total"])
	if rate := conv.ToFloat64(inv["exchange_rate"]); !near(rate, 1.10) {
		t.Fatalf("invoice booked at %v, want 1.10", rate)
	}
	gain := math.Round(total*(1.20-1.10)*100) / 100

	lines := func(dedupe string) map[string]float64 {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT a.account_subtype, tl.debit - tl.credit, tl.transaction_date::text
			FROM transaction_ledgers tl JOIN journals j ON j.id = tl.journal_id
			JOIN chart_of_accounts a ON a.id = tl.account_id
			WHERE j.tenant_id = $1 AND j.dedupe_key = $2`, tenantID, dedupe)
		must("lines "+dedupe, err)
		defer rows.Close()
		out := map[string]float64{}
		for rows.Next() {
			var subtype, date string
			var net float64
			must("scan", rows.Scan(&subtype, &net, &date))
			out[subtype] += net
			out["date:"+date] = 1
		}
		return out
	}

	res, err := fin.RevalueForeignCurrency(actx, financetypes.FXRevaluationRequest{AsOf: "2026-01-31"})
	must("revalue", err)
	if res.Items != 1 || !near(res.GainLoss, gain) || res.JournalID == "" {
		t.Fatalf("revaluation = %+v, want one item and a gain of %v", res, gain)
	}
	posted := lines("fx-revaluation:2026-01-31")
	if !near(posted["accounts_receivable"], gain) || !near(posted["exchange_gain_loss"], -gain) || posted["date:2026-01-31"] != 1 {
		t.Fatalf("revaluation lines = %v, want Dr receivable / Cr exchange gain %v on 2026-01-31", posted, gain)
	}
	reversal := lines("fx-revaluation-reversal:2026-01-31")
	if !near(reversal["accounts_receivable"], -gain) || !near(reversal["exchange_gain_loss"], gain) || reversal["date:2026-02-01"] != 1 {
		t.Fatalf("reversal lines = %v, want the mirror entry on 2026-02-01", reversal)
	}
	again, err := fin.RevalueForeignCurrency(actx, financetypes.FXRevaluationRequest{AsOf: "2026-01-31"})
	must("revalue again", err)
	if !again.AlreadyPosted || again.JournalID != res.JournalID {
		t.Fatalf("second run = %+v, want the journal already posted", again)
	}

	// Closing February revalues the invoice (still open, booked at 1.10) at
	// February's closing rate.
	period, err := crudPort.Create(actx, "FiscalPeriod", map[string]any{
		"id": uuid.NewString(), "tenant_id": tenantID, "company_id": companyID, "name": "Feb 2026",
		"start_date": "2026-02-01", "end_date": "2026-02-28", "status": "open",
	})
	must("period", err)
	_, err = fin.CloseFiscalPeriod(actx, financetypes.FiscalPeriodRequest{PeriodID: crud.Stringify(period["id"])})
	must("close February", err)
	if feb := lines("fx-revaluation:2026-02-28"); !near(feb["accounts_receivable"], gain) || feb["date:2026-02-28"] != 1 {
		t.Fatalf("February close revaluation = %v, want Dr receivable %v on 2026-02-28", feb, gain)
	}

	// February is reopened and half the invoice is received in it: closing it
	// again revalues only what is still open, not what the first close saw.
	_, err = fin.ReopenFiscalPeriod(actx, financetypes.FiscalPeriodRequest{PeriodID: crud.Stringify(period["id"]), Reason: "late receipt"})
	must("reopen February", err)
	half := math.Round(total/2*100) / 100
	_, err = fin.Payments().Create(actx, map[string]any{
		"payment_type": "receipt", "customer_id": crud.Stringify(customer["id"]), "status": "completed", "amount": half, "currency": "EUR",
		"payment_method": "bank_transfer", "paid_at": "2026-02-20T10:00:00Z", "reference_type": "invoice", "reference_id": crud.Stringify(inv["id"]),
	})
	must("receive half in February", err)
	_, err = fin.CloseFiscalPeriod(actx, financetypes.FiscalPeriodRequest{PeriodID: crud.Stringify(period["id"])})
	must("close February again", err)
	still := math.Round((total-half)*(1.20-1.10)*100) / 100
	var revalued float64
	must("revaluation on the books", db.QueryRow(ctx, `SELECT COALESCE(SUM(tl.debit - tl.credit), 0)::float8
		FROM transaction_ledgers tl JOIN journals j ON j.id = tl.journal_id
		JOIN chart_of_accounts a ON a.id = tl.account_id
		WHERE j.tenant_id = $1 AND j.journal_type = 'fx_revaluation' AND j.journal_date <= '2026-02-28' AND a.account_subtype = 'accounts_receivable'`, tenantID).Scan(&revalued))
	if !near(revalued, still) {
		t.Fatalf("receivable revaluation at the second February close = %v, want %v on the half still open", revalued, still)
	}
	rec, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{AsOf: "2026-02-28"})
	must("reconcile February", err)
	if !rec.Balanced {
		t.Fatalf("February after the second close: reconciliation = %+v", rec)
	}
	if again, err := fin.RevalueForeignCurrency(actx, financetypes.FXRevaluationRequest{AsOf: "2026-02-28"}); err != nil || !again.AlreadyPosted {
		t.Fatalf("revaluing an up-to-date day = %+v, %v; want the journal already posted", again, err)
	}

	// A rate older than the company's limit no longer converts a document.
	_, err = db.Exec(ctx, `UPDATE companies SET fx_rate_max_age_days = 10 WHERE id = $1`, companyID)
	must("limit", err)
	_, err = fin.Invoices().Create(actx, map[string]any{
		"customer_id": crud.Stringify(customer["id"]), "status": "sent", "invoice_date": "2026-03-20", "currency": "EUR",
		"items": []any{map[string]any{"description": "Consulting", "quantity": 1, "unit_price": 100}},
	})
	if err == nil || !strings.Contains(err.Error(), "older than 10 days") {
		t.Fatalf("invoice on a 48-day-old rate: err = %v, want the rate refused", err)
	}

	// The ledger is kept in the base currency: it cannot change under it.
	if _, err := crudPort.Update(actx, "Company", companyID, map[string]any{"currency": "EUR"}); err == nil {
		t.Fatal("changing the base currency of a company with journals must be refused")
	}
}
