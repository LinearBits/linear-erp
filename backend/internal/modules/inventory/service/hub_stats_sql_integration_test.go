//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The hub counts the company's products that are not archived. Low and out of
// stock are counted among the products that track inventory: a service with
// no stock is not out of stock.
func TestInventoryHubSQLStats(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Hub Stats Tenant", "Shop A")
	t.Cleanup(func() {
		for _, table := range []string{"stock_levels", "products", "warehouses"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	wh := uuid.NewString()
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Main')`, wh, tenantID, companyID)

	soap, mug, lamp, delivery, retired := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	product := `INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, track_inventory, archived)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	exec(product, soap, tenantID, companyID, "Soap", "SOAP", 5, true, false)              // none on hand: out of stock (and low)
	exec(product, mug, tenantID, companyID, "Mug", "MUG", 5, true, false)                 // 3 on hand: low
	exec(product, lamp, tenantID, companyID, "Lamp", "LAMP", 5, true, false)              // 9 on hand: fine
	exec(product, delivery, tenantID, companyID, "Delivery", "DELIVERY", 0, false, false) // a service: never out of stock
	exec(product, retired, tenantID, companyID, "Retired", "RETIRED", 5, true, true)      // archived: not counted

	level := `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand) VALUES ($1, $2, $3, $4, $5, $6)`
	exec(level, uuid.NewString(), tenantID, companyID, mug, wh, 3)
	exec(level, uuid.NewString(), tenantID, companyID, lamp, wh, 9)

	// The product census and the sellable items are catalog's
	// (catalog.stock_facts).
	catalog := stockfacts.New(pool)
	census, err := catalog.ProductCensus(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	stocked, err := catalog.StockedItems(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, "", nil, census, stocked)
	if err != nil {
		t.Fatal(err)
	}
	// Low stock is what the low stock page lists: soap (out) and mug.
	if stats.TotalProducts != 4 || stats.LowStockCount != 2 || stats.OutOfStockCount != 1 {
		t.Fatalf("stats = %+v, want 4 products, 2 low, 1 out of stock", stats)
	}

	// With a warehouse filter the count keeps the low products that warehouse
	// stocks: mug, not soap, which has no stock row.
	inMain, err := queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, wh, nil, census, stocked)
	if err != nil {
		t.Fatal(err)
	}
	if inMain.LowStockCount != 1 {
		t.Fatalf("main warehouse low stock = %d, want 1 (mug)", inMain.LowStockCount)
	}

	// Without catalog there are no items, so nothing is low.
	bare, err := queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, "", nil, census, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bare.LowStockCount != 0 || bare.TotalProducts != 4 {
		t.Fatalf("stats without stocked items = %+v, want 4 products, none low", bare)
	}
}

func TestInventoryHubSQLStats_BranchLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Hub Branch Tenant", "Shop Branch")
	t.Cleanup(func() {
		for _, table := range []string{"stock_levels", "products", "warehouses"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	whA, whB := uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $3, $4, 'Branch A'), ($2, $3, $4, 'Branch B')`, whA, whB, tenantID, companyID)
	lowInA, lowInB := uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, track_inventory) VALUES ($1, $3, $4, 'Item A', 'A', 5, true), ($2, $3, $4, 'Item B', 'B', 5, true)`, lowInA, lowInB, tenantID, companyID)
	exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand) VALUES ($1, $3, $4, $5, $6, 2), ($2, $3, $4, $7, $8, 1)`, uuid.NewString(), uuid.NewString(), tenantID, companyID, lowInA, whA, lowInB, whB)

	catalog := stockfacts.New(pool)
	census, err := catalog.ProductCensus(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	stocked, err := catalog.StockedItems(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	onlyA, err := queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, "", []string{whA}, census, stocked)
	if err != nil {
		t.Fatal(err)
	}
	if onlyA.LowStockCount != 1 || onlyA.OutOfStockCount != 1 {
		t.Fatalf("branch-limited A stats = %+v, want 1 low and 1 out of stock", onlyA)
	}
	onlyBFilterFromA, err := queryInventoryHubSQLStatsForBranches(ctx, pool, tenantID, companyID, whB, []string{whA}, census, stocked)
	if err != nil {
		t.Fatal(err)
	}
	if onlyBFilterFromA.LowStockCount != 0 {
		t.Fatalf("foreign branch filter returned %+v, want 0 low", onlyBFilterFromA)
	}
}
