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

// An entity-list widget sorted newest first shows the latest rows, not the
// lowest ids, with the columns it is configured for; a sort outside the
// entity's allowlist falls back to id order.
func TestQueryWidgetData_EntityListFollowsTheWidgetSortOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	entitywire.ManifestEntities([]pluginkit.Manifest{
		pluginkit.New("dashboard_widget_it").Title("Dashboard widget IT").
			Entity("sale", "sales").
			EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped).
			Build(),
	})
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Widget Sort Tenant", "Widget Sort Co")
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
	for i := range 5 {
		at := now.Add(-time.Duration(i) * time.Minute)
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, created_at, cashier_name)
			VALUES ($1, $2, $3, $3, 'USD', 'completed', 10, $4, $4, 'Mona')`, saleID(i), tenantID, companyID, at)
	}

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: reg, DB: pool,
	})
	svc := NewConfigService(deps, NewService(deps))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "admin"})
	list := func(sort string) []map[string]any {
		t.Helper()
		out, err := svc.QueryWidgetData(scoped, types.QueryWidgetDataRequest{
			WidgetTypeKey: "entity-list",
			Config: map[string]any{
				"entity": "Sale", "limit": 2.0, "sort": sort,
				// cashier_name is not one of a sale's lean list columns.
				"columns": []any{"total", "cashier_name"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		rows, _ := out.Data.([]map[string]any)
		if len(rows) != 2 {
			t.Fatalf("sort %q returned %d rows, want 2", sort, len(rows))
		}
		return rows
	}
	rows := list("-created_at")
	if rows[0]["id"] != saleID(0) || rows[1]["id"] != saleID(1) {
		t.Fatalf("newest-first list = %v, %v; want %s, %s", rows[0]["id"], rows[1]["id"], saleID(0), saleID(1))
	}
	if rows[0]["cashier_name"] != "Mona" {
		t.Fatalf("configured column cashier_name = %v, want Mona (row %v)", rows[0]["cashier_name"], rows[0])
	}
	if rows := list("-raw_payload"); rows[0]["id"] != saleID(4) || rows[1]["id"] != saleID(3) {
		t.Fatalf("list with a disallowed sort = %v, %v; want id order %s, %s", rows[0]["id"], rows[1]["id"], saleID(4), saleID(3))
	}
}
