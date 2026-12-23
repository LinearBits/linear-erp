//go:build integration

package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// catalogItems is catalog's sellable stock items of the company
// (catalog.stock_facts on the test database) as the items parameter of the
// low-stock queries.
func catalogItems(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID, companyID string) string {
	t.Helper()
	stocked, err := StockedItems(ctx, func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return stockfacts.New(pool), true, nil
	}, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	items, err := LowStockItemsParam(stocked)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// Low stock is decided per sellable item: a product without variants on its
// own stock, each variant of a clothes style on its stock and its own
// threshold (falling back to the style's). Inactive variants, untracked
// products and another company's items are left out. The figure counts
// products: the style with two low variants counts once.
func TestLowStockItemsSQL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Low Stock Tenant", "Shop A")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "Low Stock Tenant", "Shop B")
	t.Cleanup(func() {
		for _, table := range []string{"stock_levels", "product_warehouse_settings", "product_variants", "products", "warehouses"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	wh, whB, backRoom := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $3, $4, 'Main'), ($2, $3, $5, 'Main B'), ($6, $3, $4, 'Back room')`,
		wh, whB, tenantID, companyID, otherCompany, backRoom)

	soap, mug, shirt, untracked, otherSoap, tea, salt := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	product := `INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, track_inventory) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	exec(product, soap, tenantID, companyID, "Soap", "SOAP", 5, true)            // 3 + 1 on hand in two warehouses: low
	exec(product, mug, tenantID, companyID, "Mug", "MUG", 5, true)               // 9 on hand: fine
	exec(product, tea, tenantID, companyID, "Tea", "TEA", 5, true)               // 3 + 4 on hand in two warehouses: fine
	exec(product, shirt, tenantID, companyID, "Shirt", "SHIRT", 4, true)         // style: stock is on variants
	exec(product, untracked, tenantID, companyID, "Gift wrap", "WRAP", 5, false) // no stock tracking
	exec(product, otherSoap, tenantID, otherCompany, "Soap", "SOAP-B", 5, true)  // other company
	exec(product, salt, tenantID, companyID, "Salt", "SALT", 6, true)            // 5 on hand: low

	smallRed, largeRed, largeBlue, retired := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	variant := `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, reorder_level, is_active, attributes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)`
	exec(variant, smallRed, tenantID, companyID, shirt, "S / Red", "SHIRT-S-RED", nil, true, `{"size":"S","color":"Red"}`)     // style threshold 4, 2 on hand: low
	exec(variant, largeRed, tenantID, companyID, shirt, "L / Red", "SHIRT-L-RED", 10, true, `{"size":"L","color":"Red"}`)      // own threshold 10, 6 on hand: low
	exec(variant, largeBlue, tenantID, companyID, shirt, "L / Blue", "SHIRT-L-BLUE", nil, true, `{"size":"L","color":"Blue"}`) // 8 on hand: fine
	exec(variant, retired, tenantID, companyID, shirt, "XL / Red", "SHIRT-XL-RED", nil, false, `{"size":"XL","color":"Red"}`)  // inactive

	level := `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, quantity_on_hand)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	exec(level, uuid.NewString(), tenantID, companyID, soap, nil, wh, 3)
	exec(level, uuid.NewString(), tenantID, companyID, soap, nil, backRoom, 1)
	exec(level, uuid.NewString(), tenantID, companyID, mug, nil, wh, 9)
	exec(level, uuid.NewString(), tenantID, companyID, tea, nil, wh, 3)
	exec(level, uuid.NewString(), tenantID, companyID, tea, nil, backRoom, 4)
	exec(level, uuid.NewString(), tenantID, companyID, shirt, smallRed, wh, 2)
	exec(level, uuid.NewString(), tenantID, companyID, shirt, largeRed, wh, 6)
	exec(level, uuid.NewString(), tenantID, companyID, shirt, largeBlue, wh, 8)
	exec(level, uuid.NewString(), tenantID, companyID, untracked, nil, wh, 0)
	exec(level, uuid.NewString(), tenantID, otherCompany, otherSoap, nil, whB, 1)
	exec(level, uuid.NewString(), tenantID, companyID, salt, nil, wh, 5)

	stocked := catalogItems(ctx, t, pool, tenantID, companyID)
	rows, err := pool.Query(ctx, lowStockItemsSQL, tenantID, companyID, 10, []string{}, stocked, nil)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	type got struct {
		sku               string
		variant           bool
		onHand, threshold float64
	}
	var items []got
	var count, lowItems, productsLow int64
	for rows.Next() {
		var productID, variantID, name, variantName, sku string
		var onHand, threshold float64
		if err := rows.Scan(&productID, &variantID, &name, &variantName, &sku, &onHand, &threshold, new(string), new(string), &lowItems, &count, &productsLow); err != nil {
			t.Fatal(err)
		}
		items = append(items, got{sku, variantID != "", onHand, threshold})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []got{
		{"SHIRT-S-RED", true, 2, 4},
		{"SOAP", false, 4, 5},
		{"SALT", false, 5, 6},
		{"SHIRT-L-RED", true, 6, 10},
	}
	if count != int64(len(want)) || len(items) != len(want) || productsLow != 3 {
		t.Fatalf("count = %d, products = %d, items = %+v; want %+v of 3 products", count, productsLow, items, want)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("item %d = %+v, want %+v", i, items[i], want[i])
		}
	}

	// The limit caps the items, not the count.
	var capped int
	var cappedCount int64
	rows2, err := pool.Query(ctx, lowStockItemsSQL, tenantID, companyID, 1, []string{}, stocked, nil)
	if err != nil {
		t.Fatal(err)
	}
	for rows2.Next() {
		var a, b, c, d, e string
		var f, g float64
		var h, i int64
		if err := rows2.Scan(&a, &b, &c, &d, &e, &f, &g, new(string), new(string), &h, &cappedCount, &i); err != nil {
			t.Fatal(err)
		}
		capped++
	}
	rows2.Close()
	if capped != 1 || cappedCount != 4 {
		t.Fatalf("limit 1: rows=%d count=%d, want 1 and 4", capped, cappedCount)
	}

	// By product: one row per product shown by its lowest item, counting
	// products, with how many of its items are low.
	rows3, err := pool.Query(ctx, lowStockProductsSQL, tenantID, companyID, 10, []string{}, stocked, nil)
	if err != nil {
		t.Fatal(err)
	}
	var products []got
	var lows []int64
	var productCount, itemCount int64
	for rows3.Next() {
		var productID, variantID, name, variantName, sku string
		var onHand, threshold float64
		var low int64
		if err := rows3.Scan(&productID, &variantID, &name, &variantName, &sku, &onHand, &threshold, new(string), new(string), &low, &itemCount, &productCount); err != nil {
			t.Fatal(err)
		}
		products = append(products, got{name, variantID != "", onHand, threshold})
		lows = append(lows, low)
	}
	rows3.Close()
	wantProducts := []got{{"Shirt", true, 2, 4}, {"Soap", false, 4, 5}, {"Salt", false, 5, 6}}
	if productCount != 3 || itemCount != 4 || len(products) != 3 || fmt.Sprint(lows) != "[2 1 1]" {
		t.Fatalf("by product: count=%d items=%d rows=%+v low=%v, want %+v, 4 items, low [2 1 1]", productCount, itemCount, products, lows, wantProducts)
	}
	for i := range wantProducts {
		if products[i] != wantProducts[i] {
			t.Fatalf("product %d = %+v, want %+v", i, products[i], wantProducts[i])
		}
	}

	// Only the chosen products' low items (a purchase order drafted for them).
	var picked int64
	var pickedName string
	if err := pool.QueryRow(ctx, lowStockItemsSQL, tenantID, companyID, 10, []string{salt}, stocked, nil).Scan(
		new(string), new(string), &pickedName, new(string), new(string), new(float64), new(float64), new(string), new(string), new(int64), &picked, new(int64)); err != nil {
		t.Fatal(err)
	}
	if picked != 1 || pickedName != "Salt" {
		t.Fatalf("filtered to Salt: count=%d name=%q", picked, pickedName)
	}

	// A caller held to branches: the stock of those, for the products kept
	// there. The back room holds one soap and four teas; a role with no branch
	// has no low stock.
	for branches, want := range map[string]string{backRoom: "SOAP 1, TEA 4", "": ""} {
		held := []string{}
		if branches != "" {
			held = append(held, branches)
		}
		var low string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(sku || ' ' || on_hand, ', ' ORDER BY sku), '') FROM (`+lowStockItemsSQL+`) low`,
			tenantID, companyID, 10, []string{}, stocked, held).Scan(&low); err != nil {
			t.Fatal(err)
		}
		if low != want {
			t.Fatalf("low stock in branches %v = %q, want %q", held, low, want)
		}
	}

	// A warehouse with a level of its own is low by itself, however much the
	// others hold; a variant's own level there comes before its product's. An
	// item whose total is low keeps showing the total, and a closed warehouse
	// or another company's rows say nothing. Someone held to a branch sees that
	// branch's own level decide.
	closed := uuid.NewString()
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, is_active) VALUES ($1, $2, $3, 'Closed', false)`, closed, tenantID, companyID)
	rule := `INSERT INTO product_warehouse_settings (id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, reorder_level) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	exec(rule, uuid.NewString(), tenantID, companyID, mug, nil, backRoom, 2) // none there
	exec(rule, uuid.NewString(), tenantID, companyID, mug, nil, closed, 50)
	exec(rule, uuid.NewString(), tenantID, companyID, tea, nil, backRoom, 3) // 4 there: fine
	exec(rule, uuid.NewString(), tenantID, companyID, soap, nil, wh, 9)      // its total is low already
	exec(rule, uuid.NewString(), tenantID, companyID, shirt, nil, wh, 20)
	exec(rule, uuid.NewString(), tenantID, companyID, shirt, largeBlue, wh, 8)
	exec(rule, uuid.NewString(), tenantID, otherCompany, otherSoap, nil, whB, 90)
	for branch, want := range map[string]string{
		"":       "MUG 0/2 Back room, SALT 5/6 , SHIRT-L-BLUE 8/8 Main, SHIRT-L-RED 6/10 , SHIRT-S-RED 2/4 , SOAP 4/5 ",
		backRoom: "MUG 0/2 Back room, SOAP 1/5 ",
	} {
		var held []string
		if branch != "" {
			held = []string{branch}
		}
		var low string
		if err := pool.QueryRow(ctx, `SELECT string_agg(sku || ' ' || on_hand || '/' || threshold || ' ' || place, ', ' ORDER BY sku) FROM (`+lowStockItemsSQL+`)
			low(product_id, variant_id, name, variant_name, sku, on_hand, threshold, warehouse_id, place)`,
			tenantID, companyID, 10, []string{}, stocked, held).Scan(&low); err != nil {
			t.Fatal(err)
		}
		if low != want {
			t.Fatalf("low stock with warehouse levels in %q = %q, want %q", branch, low, want)
		}
	}
}

// Thresholds are compared as exact decimals: an item at 2.5 with 2.5 on hand
// is low, at 2.5001 it is not. An item without a threshold of its own (0)
// falls back to its minimum stock level, then to the company's low-stock
// level. Without catalog there are no items, so nothing is low.
func TestLowStockItemsSQL_ExactThresholds(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Exact Low Stock Tenant", "Shop A")
	t.Cleanup(func() {
		for _, table := range []string{"stock_levels", "products", "warehouses", "system_settings"} {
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
	exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES ($1, $2, $3, 'inventory', 'low_stock_threshold', '"4"'::jsonb)`, uuid.NewString(), tenantID, companyID)

	half, above, plain, minOnly := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	product := `INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, min_stock_level, track_inventory)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true)`
	exec(product, half, tenantID, companyID, "Half", "HALF", "2.5", nil)    // 2.5 on hand: low, at the threshold
	exec(product, above, tenantID, companyID, "Above", "ABOVE", "2.5", nil) // 2.5001 on hand: fine
	exec(product, plain, tenantID, companyID, "Plain", "PLAIN", "0", "0")   // no threshold: the company's 4, 3 on hand: low
	exec(product, minOnly, tenantID, companyID, "Min", "MIN", nil, "1.5")   // minimum 1.5, 1 on hand: low
	level := `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand) VALUES ($1, $2, $3, $4, $5, $6)`
	exec(level, uuid.NewString(), tenantID, companyID, half, wh, "2.5")
	exec(level, uuid.NewString(), tenantID, companyID, above, wh, "2.5001")
	exec(level, uuid.NewString(), tenantID, companyID, plain, wh, "3")
	exec(level, uuid.NewString(), tenantID, companyID, minOnly, wh, "1")

	query := func(items string) (skus []string, thresholds []string) {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT sku, threshold::text FROM (`+lowStockItemsSQL+`) low ORDER BY sku`,
			tenantID, companyID, 10, []string{}, items, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var sku, threshold string
			if err := rows.Scan(&sku, &threshold); err != nil {
				t.Fatal(err)
			}
			skus, thresholds = append(skus, sku), append(thresholds, threshold)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return skus, thresholds
	}
	skus, thresholds := query(catalogItems(ctx, t, pool, tenantID, companyID))
	if got, want := fmt.Sprint(skus, thresholds), "[HALF MIN PLAIN] [2.5 1.5 4]"; got != want {
		t.Fatalf("low items = %s, want %s", got, want)
	}

	noCatalog, err := LowStockItemsParam(nil)
	if err != nil {
		t.Fatal(err)
	}
	if skus, _ := query(noCatalog); len(skus) != 0 {
		t.Fatalf("without catalog items = %v, want none", skus)
	}
}
