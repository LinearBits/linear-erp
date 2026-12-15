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

func TestDailyDemandIncludesCreditNoteVoidStockMovements(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString()}}
	product, warehouse := uuid.NewString(), uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants(id,name) VALUES ($1,'Demand Tenant')`, scope.TenantID)
	exec(`INSERT INTO companies(id,tenant_id,name,currency) VALUES ($1,$2,'Demand Company','USD')`, scope.CompanyID, scope.TenantID)
	exec(`INSERT INTO products(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'Demand Product')`, product, scope.TenantID, scope.CompanyID)
	exec(`INSERT INTO warehouses(id,tenant_id,company_id,name) VALUES ($1,$2,$3,'Demand Warehouse')`, warehouse, scope.TenantID, scope.CompanyID)
	for _, row := range []struct {
		kind, reference string
		quantity        int
	}{
		{"sale", "invoice", -4},
		{"return_restock", "credit_note", 2},
		{"adjustment", "credit_note_void", -2},
		{"adjustment", "stock_count", -10},
	} {
		exec(`INSERT INTO stock_movements(id,tenant_id,company_id,product_id,warehouse_id,movement_type,reference_type,quantity,moved_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'2026-09-20T12:00:00Z')`,
			uuid.NewString(), scope.TenantID, scope.CompanyID, product, warehouse, row.kind, row.reference, row.quantity)
	}
	day := time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)
	got, err := dailyDemand(ctx, tx, scope, modelSettings{productID: product, warehouseID: warehouse}, day, day.AddDate(0, 0, 1), time.UTC)
	if err != nil || len(got) != 1 || got[day] != 4 {
		t.Fatalf("demand = %v, %v; want 4 net sold and no stock-count adjustment", got, err)
	}
}
