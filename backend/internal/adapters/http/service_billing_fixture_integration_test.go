//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// serviceBilling is a company with finance, sales, memberships and bookings
// wired together as the app wires them: what a membership or a booking raises
// is a real invoice with a real journal.
type serviceBilling struct {
	t           *testing.T
	pool        *pgxpool.Pool
	scope       context.Context
	tenantID    string
	companyID   string
	port        plugincaps.CRUDPort
	deps        pluginkit.ServiceDeps
	tx          *typedrepo.TxManager
	finance     financeservice.Service
	sales       *salesservice.DefaultService
	memberships *membershipsservice.Service
	bookings    *bookingsservice.Service
}

func newServiceBilling(t *testing.T) *serviceBilling {
	t.Helper()
	pool, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	f := &serviceBilling{t: t, pool: pool, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, f.tenantID, f.companyID, "Service Billing Tenant", "Service Billing Company")
	entityRepo := repository.NewPostgresEntityRepository(pool)
	f.port = crud.NewCRUDPort(entityRepo)
	f.tx = typedrepo.NewTxManager(pool)
	f.deps = httpTestDepsWith(f.port, pluginkit.ServiceDeps{
		Config: testutil.Config(), Audit: crud.NewRepoAuditWriter(entityRepo), TxMgr: f.tx, DB: pool,
	})
	f.finance = financeservice.NewService(f.deps, finrepo.NewRepository(pool))
	registerIntegrationFinancePosting(f.deps.Registry, f.finance, f.port, pool, f.tx)
	registerIntegrationCorePorts(f.deps)
	f.deps.Registry.Register(plugincaps.CapTaxCalculation, integrationTaxPort(pool))
	f.memberships = membershipsservice.New(f.deps)
	f.bookings = bookingsservice.New(f.deps)
	f.deps.Registry.Register(plugincaps.CapMembershipBilling, plugincaps.SourceBillingPort(f.memberships))
	f.deps.Registry.Register(plugincaps.CapMembershipTiers, plugincaps.MembershipTiersPort(f.memberships))
	f.deps.Registry.Register(plugincaps.CapBookingBilling, plugincaps.SourceBillingPort(f.bookings))
	services := crud.NewServiceRegistry()
	services.Register("Invoice", f.finance.Invoices())
	before := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(services)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(before) })
	crud.RegisterEntity("Member", "memberships", f.deps)
	f.sales = salesservice.NewService(f.deps).(*salesservice.DefaultService)
	f.scope = f.as("it-service-billing")
	_, err := f.finance.SeedChartOfAccounts(f.scope, financetypes.SeedChartOfAccountsRequest{})
	f.must("seed the chart of accounts", err)
	return f
}

func (f *serviceBilling) as(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: userID, Role: "tenant_admin"})
}

func (f *serviceBilling) must(step string, err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%s: %v", step, err)
	}
}

func (f *serviceBilling) create(entity string, row map[string]any) string {
	f.t.Helper()
	row["id"], row["tenant_id"], row["company_id"] = uuid.NewString(), f.tenantID, f.companyID
	_, err := f.port.Create(f.scope, entity, row)
	f.must("create "+entity, err)
	return conv.AsString(row["id"])
}

func (f *serviceBilling) get(entity, id string) map[string]any {
	f.t.Helper()
	row, err := f.port.Get(f.scope, entity, id)
	f.must("read "+entity, err)
	return row
}

func (f *serviceBilling) set(entity, id string, patch map[string]any) {
	f.t.Helper()
	_, err := f.port.Update(f.scope, entity, id, patch)
	f.must("update "+entity, err)
}

// count counts rows of this tenant.
func (f *serviceBilling) count(from string, args ...any) int {
	f.t.Helper()
	var n int
	f.must("count "+from, f.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+from+` AND tenant_id = '`+f.tenantID+`'::uuid`, args...).Scan(&n))
	return n
}

// posted is what is on an account (debit less credit), named as the chart names it.
func (f *serviceBilling) posted(code string) float64 {
	f.t.Helper()
	var balance float64
	f.must("read account "+code, f.pool.QueryRow(context.Background(), `
		SELECT COALESCE(sum(l.debit - l.credit), 0)::float8 FROM transaction_ledgers l
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND a.account_code = $3`, f.tenantID, f.companyID, code).Scan(&balance))
	return balance
}

func (f *serviceBilling) handler(module string, register func(*functions.Registry)) http.Handler {
	f.t.Helper()
	return residualFunctionHandler(f.t, f.tenantID, f.companyID, module, repository.NewPostgresEntityRepository(f.pool), register)
}

func (f *serviceBilling) setting(category, key, value string) {
	f.t.Helper()
	f.create("SystemSetting", map[string]any{"category": category, "setting_key": key, "setting_value": value, "data_type": "json"})
}
