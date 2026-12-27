//go:build integration

package stockfacts

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestStockFactsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Facts Tenant", "Facts Shop")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "Facts Tenant", "Other Shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"product_variants", "products", "categories", "tax_zones", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	category := uuid.NewString()
	exec(`INSERT INTO categories (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Bath')`, category, tenantID, companyID)
	soap, camera, shirt, retired, elsewhere := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	product := `INSERT INTO products (id, tenant_id, company_id, name, sku, category_id, track_inventory, track_serial_numbers, archived)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9)`
	exec(product, soap, tenantID, companyID, "Soap", "SOAP", category, true, false, false)
	exec(product, camera, tenantID, companyID, "Camera", "CAM", "", true, true, false)
	exec(product, shirt, tenantID, companyID, "Shirt", "SHIRT", "", false, false, false)
	exec(product, retired, tenantID, companyID, "Retired", "OLD", "", true, false, true)
	exec(product, elsewhere, tenantID, otherCompany, "Elsewhere", "ELSE", "", true, false, false)
	batchVariant := uuid.NewString()
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, is_active, track_batches)
		VALUES ($1, $2, $3, $4, 'M', 'SHIRT-M', true, true)`, batchVariant, tenantID, companyID, shirt)

	p := New(pool)

	cameraKey := plugincaps.TrackingKey{ProductID: camera}
	shirtKey := plugincaps.TrackingKey{ProductID: shirt, VariantID: batchVariant}
	elsewhereKey := plugincaps.TrackingKey{ProductID: elsewhere}
	flags, err := p.ProductTracking(ctx, tenantID, companyID, []plugincaps.TrackingKey{cameraKey, shirtKey, elsewhereKey, cameraKey})
	if err != nil {
		t.Fatal(err)
	}
	if !flags[cameraKey].Serial || flags[cameraKey].Batch || !flags[shirtKey].Batch || flags[shirtKey].Serial {
		t.Fatalf("tracking flags = %+v", flags)
	}
	if flags[cameraKey].Name != "Camera" || flags[shirtKey].Name != "Shirt" {
		t.Fatalf("product names = %+v", flags)
	}
	if _, found := flags[elsewhereKey]; found || len(flags) != 2 {
		t.Fatalf("another company's product was answered: %+v", flags)
	}

	if name, found, err := p.StyleWithVariants(ctx, tenantID, []string{soap, shirt}); err != nil || !found || name != "Shirt" {
		t.Fatalf("StyleWithVariants = %q, %v, %v; want Shirt", name, found, err)
	}
	if _, found, err := p.StyleWithVariants(ctx, tenantID, []string{soap, camera}); err != nil || found {
		t.Fatalf("plain products reported as a style: %v, %v", found, err)
	}

	census, err := p.ProductCensus(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	wantTracked := []string{soap, camera}
	slices.Sort(wantTracked)
	if census.Total != 3 || !slices.Equal(census.TrackedIDs, wantTracked) {
		t.Fatalf("census = %+v, want 3 live products, soap and camera tracked", census)
	}

	labels, err := p.ProductLabels(ctx, tenantID, []string{soap, camera, uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if labels[soap] != (plugincaps.ProductLabel{Name: "Soap", SKU: "SOAP", Category: "Bath"}) ||
		labels[camera] != (plugincaps.ProductLabel{Name: "Camera", SKU: "CAM"}) || len(labels) != 2 {
		t.Fatalf("labels = %+v", labels)
	}
}

// The sellable stock items: each active variant of a style, or the product
// itself without active variants, of the company's live, active products that
// track inventory. A variant's threshold is its own reorder or minimum level,
// then its product's; "0" when it has none. Thresholds keep their decimals.
func TestStockedItemsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Stocked Tenant", "Stocked Shop")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "Stocked Tenant", "Other Shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"product_variants", "products", "tax_zones", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	salt, plain, minOnly, shirt := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	wrap, retired, paused, elsewhere := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	product := `INSERT INTO products (id, tenant_id, company_id, name, sku, reorder_level, min_stock_level, track_inventory, archived, is_active)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10)`
	exec(product, salt, tenantID, companyID, "Salt", "SALT", "2.5", nil, true, false, true)
	exec(product, plain, tenantID, companyID, "Plain", "", "0", "0", true, false, true)
	exec(product, minOnly, tenantID, companyID, "Min", "MIN", nil, "1.25", true, false, true)
	exec(product, shirt, tenantID, companyID, "Shirt", "SHIRT", "4", nil, true, false, true)
	exec(product, wrap, tenantID, companyID, "Gift wrap", "WRAP", "5", nil, false, false, true)  // does not track stock
	exec(product, retired, tenantID, companyID, "Retired", "OLD", "5", nil, true, true, true)    // archived
	exec(product, paused, tenantID, companyID, "Paused", "PAUSED", "5", nil, true, false, false) // inactive
	exec(product, elsewhere, tenantID, otherCompany, "Elsewhere", "ELSE", "5", nil, true, false, true)
	small, large, plainSize, retiredSize := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	variant := `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, reorder_level, min_stock_level, is_active)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, $9)`
	exec(variant, small, tenantID, companyID, shirt, "S", "SHIRT-S", "10", nil, true)
	exec(variant, large, tenantID, companyID, shirt, "L", "", nil, "0.5", true)
	exec(variant, plainSize, tenantID, companyID, shirt, "M", "SHIRT-M", nil, nil, true)
	exec(variant, retiredSize, tenantID, companyID, shirt, "XL", "SHIRT-XL", "3", nil, false)
	// What a reorder rule is told besides: a variant's own quantity and cost
	// come before its product's.
	exec(`UPDATE products SET reorder_quantity = 24, max_stock_level = 90, cost_price = 3.5, lead_time_days = 6 WHERE id = $1`, shirt)
	exec(`UPDATE product_variants SET reorder_quantity = 12, cost_price = 4 WHERE id = $1`, small)

	items, err := New(pool).StockedItems(ctx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(items, func(a, b plugincaps.StockedItem) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.VariantName, b.VariantName)
	})
	want := []plugincaps.StockedItem{
		{ProductID: minOnly, Name: "Min", SKU: "MIN", Threshold: "1.25"},
		{ProductID: plain, Name: "Plain", Threshold: "0"},
		{ProductID: salt, Name: "Salt", SKU: "SALT", Threshold: "2.5"},
		{ProductID: shirt, VariantID: large, Name: "Shirt", VariantName: "L", SKU: "SHIRT", Threshold: "0.5", ReorderQuantity: 24, MaxStockLevel: 90, UnitCost: 3.5, LeadTimeDays: 6},
		{ProductID: shirt, VariantID: plainSize, Name: "Shirt", VariantName: "M", SKU: "SHIRT-M", Threshold: "4", ReorderQuantity: 24, MaxStockLevel: 90, UnitCost: 3.5, LeadTimeDays: 6},
		{ProductID: shirt, VariantID: small, Name: "Shirt", VariantName: "S", SKU: "SHIRT-S", Threshold: "10", ReorderQuantity: 12, MaxStockLevel: 90, UnitCost: 4, LeadTimeDays: 6},
	}
	if !slices.Equal(items, want) {
		t.Fatalf("stocked items =\n%+v\nwant\n%+v", items, want)
	}
}
