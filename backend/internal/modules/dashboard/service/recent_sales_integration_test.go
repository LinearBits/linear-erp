//go:build integration

package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// The home dashboard's recent sales are the company's latest five, newest
// first, whatever order their ids sort in.
func TestGetDashboardData_RecentSalesAreTheLatestOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	// The entities the dashboard reads through the entity repository.
	entitywire.ManifestEntities([]pluginkit.Manifest{
		pluginkit.New("dashboard_it").Title("Dashboard IT").
			Entity("product", "products").Entity("customer", "customers").Entity("sale", "sales").
			Entity("invoice", "invoices").Entity("salesorder", "sales_orders").
			EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped).
			Build(),
	})
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Recent Sales Tenant", "Recent Sales Co")
	t.Cleanup(func() {
		for _, table := range []string{"sales", "registers"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $1, 'Till')`, companyID, tenantID)
	// Ids sort oldest-last: sale 0 is the newest and has the highest id.
	now := time.Now().UTC()
	prefix := uuid.NewString()
	saleID := func(i int) string { return fmt.Sprintf("%s-%d", prefix, 9-i) }
	for i := range 7 {
		at := now.Add(-time.Duration(i) * time.Minute)
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, created_at)
			VALUES ($1, $2, $3, $3, 'USD', 'completed', 10, $4, $4)`, saleID(i), tenantID, companyID, at)
	}

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: reg, DB: pool,
	}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "admin"})
	out, err := svc.GetDashboardData(scoped, types.DashboardRequest{Period: "today"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.RecentSales) != 5 || out.Metrics["total_sales"] != int64(7) {
		t.Fatalf("recent sales = %d rows of %v sales, want 5 of 7", len(out.RecentSales), out.Metrics["total_sales"])
	}
	for i, sale := range out.RecentSales {
		if sale["id"] != saleID(i) {
			t.Fatalf("recent sale %d = %v, want %s (newest first)", i, sale["id"], saleID(i))
		}
	}
}
