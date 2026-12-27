//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestLoadPlanReceiptsByWarehouse(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString()}}
	product, south := uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants(id,name) VALUES ($1,'Plan Tenant')`, scope.TenantID)
	exec(`INSERT INTO companies(id,tenant_id,name,currency) VALUES ($1,$2,'Plan Company','USD')`, scope.CompanyID, scope.TenantID)
	exec(`INSERT INTO products(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'Plan Product')`, product, scope.TenantID, scope.CompanyID)
	exec(`INSERT INTO warehouses(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'South')`, south, scope.TenantID, scope.CompanyID)
	order := func(warehouse any, quantity int) {
		id := uuid.NewString()
		exec(`INSERT INTO purchase_orders(id,tenant_id,company_id,status,warehouse_id) VALUES ($1,$2,$3,'sent',$4)`,
			id, scope.TenantID, scope.CompanyID, warehouse)
		exec(`INSERT INTO purchase_order_items(id,tenant_id,company_id,purchase_order_id,product_id,quantity) VALUES ($1,$2,$3,$4,$5,$6)`,
			uuid.NewString(), scope.TenantID, scope.CompanyID, id, product, quantity)
	}
	order(south, 60)
	order(nil, 10)
	// A shipped transfer has left one warehouse and is coming to the other;
	// one still a draft is on the shelf it is counted on.
	north := uuid.NewString()
	exec(`INSERT INTO warehouses(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'North')`, north, scope.TenantID, scope.CompanyID)
	for status, quantity := range map[string]int{"in_transit": 7, "draft": 100, "received": 200} {
		id := uuid.NewString()
		exec(`INSERT INTO stock_transfers(id,tenant_id,company_id,status,from_warehouse_id,to_warehouse_id) VALUES ($1,$2,$3,$4,$5,$6)`,
			id, scope.TenantID, scope.CompanyID, status, south, north)
		exec(`INSERT INTO stock_transfer_items(id,tenant_id,company_id,stock_transfer_id,product_id,quantity) VALUES ($1,$2,$3,$4,$5,$6)`,
			uuid.NewString(), scope.TenantID, scope.CompanyID, id, product, quantity)
	}

	got, err := loadPlanReceipts(ctx, tx, scope, []string{product}, time.UTC, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	perWarehouse := map[string]float64{}
	for _, r := range got {
		perWarehouse[r.warehouseID] += r.Quantity
	}
	if len(got) != 3 || perWarehouse[south] != 60 || perWarehouse[""] != 10 || perWarehouse[north] != 7 {
		t.Fatalf("receipts = %v, want 60 for the south, 7 for the north and 10 for no warehouse", perWarehouse)
	}
}
