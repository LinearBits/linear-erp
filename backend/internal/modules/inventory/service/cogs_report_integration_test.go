//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCOGSReportTotalsIncludeProductsBeyondTheRowCap(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, warehouseID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "COGS Tenant", "COGS Company")
	// Keep the report and its fixtures on one connection so rollback can
	// discard the products without thousands of foreign key checks.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("roll back COGS fixture: %v", err)
		}
	}()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO warehouses(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'COGS Warehouse')`, warehouseID, tenantID, companyID)
	exec(`INSERT INTO products(id,tenant_id,company_id,name,sku)
		SELECT $2 || ':p:' || n, $1, $2, 'COGS Product ' || n, 'COGS-' || n FROM generate_series(1,$3) n`, tenantID, companyID, cogsReportRowCap+1)
	exec(`INSERT INTO stock_movements(id,tenant_id,company_id,warehouse_id,product_id,movement_type,quantity,unit_cost,moved_at)
		SELECT $2 || ':m:' || n, $1, $2, $3, $2 || ':p:' || n, 'sale', -1, 2,
			CASE WHEN n = $4 THEN '2026-06-16T12:00:00Z'::timestamptz ELSE '2026-06-15T12:00:00Z'::timestamptz END
		FROM generate_series(1,$4) n`, tenantID, companyID, warehouseID, cogsReportRowCap+1)

	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": companyID, "tenant_id": tenantID, "currency": "USD"})
	deps := inventoryTestDeps(crud.NewCRUDPort(mock))
	deps.ReadPool = conn
	svc := NewService(deps)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	for _, tc := range []struct {
		end       string
		count     int
		truncated bool
	}{
		{"2026-06-16", cogsReportRowCap + 1, true},
		{"2026-06-15", cogsReportRowCap, false},
	} {
		out, err := svc.GetCOGSReport(ctx, types.GetCOGSReportRequest{DateFrom: "2026-06-15", DateTo: tc.end})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Rows) != cogsReportRowCap || out.TotalCOGS != float64(tc.count*2) || out.Truncated != tc.truncated {
			t.Errorf("through %s: got %d rows, total %v, truncated %v; want %d rows, total %d, truncated %v",
				tc.end, len(out.Rows), out.TotalCOGS, out.Truncated, cogsReportRowCap, tc.count*2, tc.truncated)
		}
	}
}
