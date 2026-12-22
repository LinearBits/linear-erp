//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	taxmodule "github.com/LinearBits/linear-erp/internal/modules/tax"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// financeBooks is one company with the standard chart, 14% VAT and the finance
// and reports modules on the test database, called through their functions.
// Its rows stay behind: posted ledger lines cannot be deleted, and every test
// has a tenant of its own.
type financeBooks struct {
	t                   *testing.T
	db                  *pgxpool.Pool
	ctx                 context.Context
	tenantID, companyID string
	crud                plugincaps.CRUDPort
	fin                 financeservice.Service
	reports             reportsservice.ReportService
	registry            *functions.Registry
	deps                pluginkit.ServiceDeps
}

func newFinanceBooks(t *testing.T, authz plugincaps.AuthorizationPort) *financeBooks {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := testutil.OpenIntegrationPool(t, ctx)
	b := &financeBooks{t: t, db: db, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, b.tenantID, b.companyID, "Books Tenant", "Books Co")
	b.exec(ctx, `UPDATE tax_zones SET is_default = false WHERE id = $1`, "flow-tax-zone-"+b.companyID)
	zoneID := uuid.NewString()
	b.exec(ctx, `INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default) VALUES ($1, $2, $3, 'Home', true)`, zoneID, b.tenantID, b.companyID)
	b.exec(ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		VALUES ($1, $2, $3, $4, 'VAT', 14, 1, false)`, uuid.NewString(), b.tenantID, b.companyID, zoneID)

	b.crud = crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authz)
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(b.crud))
	reg.Register(plugincaps.CapTaxCalculation, taxmodule.NewTaxCalculationPort(
		taxservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: b.crud, Registry: reg}), taxrepo.NewPostgresRepository(db, nil)), b.crud))
	b.deps = depstest.Complete(pluginkit.ServiceDeps{CRUD: b.crud, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(b.deps)
	financeRepo := finrepo.NewRepository(db)
	b.fin = financeservice.NewService(b.deps, financeRepo)
	reg.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(b.fin, b.crud))
	reg.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(b.fin, financeRepo, b.crud, nil))
	b.reports = reportsservice.NewService(b.deps)
	b.registry = functions.NewRegistry()
	financeservice.RegisterFunctions(b.registry, b.fin)
	reportsservice.RegisterFunctions(b.registry, b.reports)
	b.ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID, UserID: "it-accountant", Role: "tenant_admin"})
	_, err := b.fin.SeedChartOfAccounts(b.ctx, financetypes.SeedChartOfAccountsRequest{})
	b.must("seed chart", err)
	return b
}

func (b *financeBooks) must(step string, err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatalf("%s: %v", step, err)
	}
}

func (b *financeBooks) exec(ctx context.Context, sql string, args ...any) {
	b.t.Helper()
	_, err := b.db.Exec(ctx, sql, args...)
	b.must("exec", err)
}

// call dispatches a function as the API does and answers with its JSON.
func (b *financeBooks) call(ctx context.Context, name string, payload map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(payload)
	b.must("payload", err)
	result, err := b.registry.Dispatch(ctx, name, raw)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(result)
	b.must("encode "+name, err)
	var out map[string]any
	b.must("decode "+name, json.Unmarshal(encoded, &out))
	return out, nil
}

func (b *financeBooks) mustCall(name string, payload map[string]any) map[string]any {
	b.t.Helper()
	out, err := b.call(b.ctx, name, payload)
	b.must(name, err)
	return out
}

func (b *financeBooks) create(entity string, row map[string]any) string {
	b.t.Helper()
	id := uuid.NewString()
	row["id"], row["tenant_id"], row["company_id"] = id, b.tenantID, b.companyID
	_, err := b.crud.Create(b.ctx, entity, row)
	b.must("create "+entity, err)
	return id
}

func (b *financeBooks) get(entity, id string) map[string]any {
	b.t.Helper()
	row, err := b.crud.Get(b.ctx, entity, id)
	b.must("get "+entity, err)
	return row
}

// issue creates an invoice of one line and issues it on a day.
func (b *financeBooks) issue(date string, net float64, row map[string]any) string {
	b.t.Helper()
	row["status"], row["invoice_date"] = "sent", date
	row["items"] = []any{map[string]any{"description": "Service", "quantity": 1, "unit_price": net}}
	inv, err := b.fin.Invoices().Create(b.ctx, row)
	b.must("issue invoice", err)
	return crud.Stringify(inv["id"])
}

func (b *financeBooks) account(code string) string {
	b.t.Helper()
	var id string
	b.must("account "+code, b.db.QueryRow(b.ctx, `SELECT id FROM chart_of_accounts
		WHERE tenant_id = $1 AND company_id = $2 AND account_code = $3 AND deleted_at IS NULL`, b.tenantID, b.companyID, code).Scan(&id))
	return id
}

// balance is an account's posted debit less credit up to a day ("" for all).
func (b *financeBooks) balance(code, upTo string) float64 {
	b.t.Helper()
	var v float64
	b.must("balance "+code, b.db.QueryRow(b.ctx, `SELECT COALESCE(SUM(tl.debit - tl.credit), 0)::float8
		FROM transaction_ledgers tl JOIN journals j ON j.id = tl.journal_id AND j.tenant_id = tl.tenant_id AND j.status IN ('posted', 'reversed')
		WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.account_id = $3 AND ($4 = '' OR j.journal_date <= NULLIF($4, '')::date)`,
		b.tenantID, b.companyID, b.account(code), upTo).Scan(&v))
	return v
}

func (b *financeBooks) count(sql string, args ...any) int {
	b.t.Helper()
	var n int
	b.must("count", b.db.QueryRow(b.ctx, sql, args...).Scan(&n))
	return n
}

func (b *financeBooks) taxSummary(from, to string) *reportstypes.TaxSummaryResponse {
	b.t.Helper()
	tax, err := b.reports.GetTaxSummary(b.ctx, reportstypes.ReportRequest{TenantID: b.tenantID, CompanyID: b.companyID, DateFrom: from, DateTo: to})
	b.must("tax summary", err)
	return tax
}

func amount(row map[string]any, field string) float64 { return conv.ToFloat64(row[field]) }
