//go:build integration

package inventory

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/stockfacts"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The dashboard's low-stock figure on Postgres: products at or below their
// reorder threshold, optionally only some products.
func TestLowStockPortOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Low Stock Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Low Stock Co', 'EGP')`, co, tn)
	wh, low, ok, none := "dw-"+co, "dp-low-"+co, "dp-ok-"+co, "dp-none-"+co
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($3, $1::uuid, $2, 'Main')`, tn, co, wh)
	// low is under its reorder level, ok above it, none has no threshold.
	exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level) VALUES
		($3, $1::uuid, $2, 'Low', 'D-LOW', 5), ($4, $1::uuid, $2, 'Ok', 'D-OK', 10),
		($5, $1::uuid, $2, 'None', 'D-NONE', 0)`, tn, co, low, ok, none)
	exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand) VALUES
		('ds-low-'||$2, $1::uuid, $2, $3, $5, 3), ('ds-ok-'||$2, $1::uuid, $2, $4, $5, 50)`, tn, co, low, ok, wh)
	// style has two low variants and a fine one: it counts once, shown by its
	// lowest variant.
	style, small, large, xl := "dp-style-"+co, "dv-s-"+co, "dv-l-"+co, "dv-xl-"+co
	exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level) VALUES ($3, $1::uuid, $2, 'Style', 'D-STYLE', 4)`, tn, co, style)
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active, attributes) VALUES
		($4, $1::uuid, $2, $3, 'S', 'D-STYLE-S', true, '{}'::jsonb), ($5, $1::uuid, $2, $3, 'L', 'D-STYLE-L', true, '{}'::jsonb),
		($6, $1::uuid, $2, $3, 'XL', 'D-STYLE-XL', true, '{}'::jsonb)`, tn, co, style, small, large, xl)
	exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, quantity_on_hand) VALUES
		('ds-s-'||$2, $1::uuid, $2, $3, $4, $7, 2), ('ds-l-'||$2, $1::uuid, $2, $3, $5, $7, 1),
		('ds-xl-'||$2, $1::uuid, $2, $3, $6, $7, 9)`, tn, co, style, small, large, xl, wh)

	// The sellable items are catalog's (catalog.stock_facts), read in the
	// test's transaction.
	catalog := stockfacts.New(pool)
	port := NewLowStockPort(pool, func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return catalog, true, nil
	})
	count, sample, err := port.LowStockCountAndSample(ctx, plugincaps.LowStockQuery{TenantID: tn, CompanyID: co, SampleLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || len(sample) != 2 {
		t.Fatalf("low stock = %d %v, want 2 products (style, low)", count, sample)
	}
	if s := sample[0]; s["id"] != style || s["variant_id"] != large || s["stock_quantity"] != 1.0 || s["threshold"] != 4.0 || s["low_items"] != 2.0 {
		t.Fatalf("first = %v, want style by its lowest variant L, 2 low items", s)
	}
	if s := sample[1]; s["id"] != low || s["stock_quantity"] != 3.0 || s["threshold"] != 5.0 || s["variant_id"] != nil || s["low_items"] != 1.0 {
		t.Fatalf("second = %v, want %s", s, low)
	}
	restricted := func(ids ...string) int64 {
		t.Helper()
		n, _, err := port.LowStockCountAndSample(ctx, plugincaps.LowStockQuery{TenantID: tn, CompanyID: co, ProductIDs: ids, Restricted: true})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if restricted(low) != 1 || restricted(style, low) != 2 || restricted(ok, none) != 0 || restricted() != 0 {
		t.Fatal("a restricted query counts only the listed products")
	}

	// Without catalog there are no sellable items, so nothing is low.
	for name, source := range map[string]func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error){
		"unavailable": func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return nil, false, nil },
		"unset":       nil,
	} {
		n, sample, err := NewLowStockPort(pool, source).LowStockCountAndSample(ctx, plugincaps.LowStockQuery{TenantID: tn, CompanyID: co})
		if err != nil || n != 0 || sample == nil || len(sample) != 0 {
			t.Fatalf("%s catalog: %d %v %v, want 0 and an empty sample", name, n, sample, err)
		}
	}
}
