package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestVariantSaveCannotSetStatusOrStock(t *testing.T) {
	if err := rejectVariantInventoryWrite(map[string]any{"status": "active"}); err == nil {
		t.Fatal("status must be refused")
	}
	if err := rejectVariantInventoryWrite(map[string]any{"stock_quantity": 4}); err == nil {
		t.Fatal("stock quantity must be refused")
	}
	if err := rejectVariantInventoryWrite(map[string]any{"warehouse_stock": map[string]any{"w1": 2}}); err == nil {
		t.Fatal("warehouse stock must be refused")
	}
	data := map[string]any{"name": "Red", "sku": "RED"}
	defaultVariantActive(data)
	if data["is_active"] != true {
		t.Fatalf("is_active = %#v", data["is_active"])
	}
	svc := seededCatalogService()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := svc.variantOnUpdate(ctx, "v1", map[string]any{"stock_quantity": 9}); err == nil {
		t.Fatal("generic variant update must not set stock")
	}
	row, _ := svc.repo.Get(ctx, "ProductVariant", "v1")
	if row != nil {
		if _, ok := row["stock_quantity"]; ok {
			t.Fatalf("stock changed to %#v", row["stock_quantity"])
		}
	}
}

func TestProductSaveCannotSetStatusOrStock(t *testing.T) {
	if err := productOnCreate(context.Background(), map[string]any{"name": "Mug", "stock_quantity": 40}); err == nil {
		t.Fatal("a product save must not set stock")
	}
	if err := productOnCreate(context.Background(), map[string]any{"name": "Mug", "status": "active"}); err == nil {
		t.Fatal("a product has no status")
	}
	data := map[string]any{"name": "Mug"}
	if err := productOnCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["is_active"] != true {
		t.Fatalf("is_active = %#v, want true", data["is_active"])
	}
	svc := seededCatalogService()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := svc.productOnUpdate(ctx, "p1", map[string]any{"stock_quantity": 9}); err == nil {
		t.Fatal("a product update must not set stock")
	}
	if err := svc.productOnUpdate(ctx, "p1", map[string]any{"name": "Updated mug"}); err != nil {
		t.Fatalf("rename product: %v", err)
	}
}

func TestProductOnCreate(t *testing.T) {
	for _, tc := range []struct {
		data map[string]any
		want string
	}{
		{map[string]any{"name": "Mug"}, plugincaps.InventoryAccount},
		{map[string]any{"name": "Oak", "product_type": "raw_material"}, plugincaps.RawMaterialsInventoryAccount},
		{map[string]any{"name": "Chair", "inventory_account": " finished_goods_inventory "}, plugincaps.FinishedGoodsInventoryAccount},
	} {
		if err := productOnCreate(context.Background(), tc.data); err != nil {
			t.Fatal(err)
		}
		if tc.data["inventory_account"] != tc.want {
			t.Fatalf("%v: inventory_account = %v, want %s", tc.data["name"], tc.data["inventory_account"], tc.want)
		}
	}
	if err := productOnCreate(context.Background(), map[string]any{"inventory_account": "cash"}); !apperr.IsBadRequest(err) {
		t.Fatalf("unknown account: want validation error, got %v", err)
	}
}

func seededCatalogService() *DefaultService {
	mock := testutil.NewMockEntityRepository()
	base := map[string]any{"tenant_id": "t1", "company_id": "c1", "inventory_account": "inventory",
		"cost_price": nil, "track_serial_numbers": false, "track_batches": false}
	for _, id := range []string{"p1", "p2"} {
		row := map[string]any{"id": id}
		for k, v := range base {
			row[k] = v
		}
		mock.Seed("Product", row)
	}
	mock.Seed("ProductVariant", map[string]any{"id": "v1", "product_id": "p2", "tenant_id": "t1", "company_id": "c1", "cost_price": 2.0, "track_batches": false})
	mock.Seed("ProductVariant", map[string]any{"id": "v2", "product_id": "p2", "tenant_id": "t1", "company_id": "c1", "cost_price": 2.0, "track_batches": false})
	mock.Seed("StockMovement", map[string]any{"id": "m1", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "product_variant_id": "v1", "quantity": 1})
	return &DefaultService{repo: crud.NewCRUDPort(mock), publish: &priceEventRecorder{}}
}

func TestProductOnUpdate_StockBoundFieldsFixedOnceStockMoved(t *testing.T) {
	svc := seededCatalogService()
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		id      string
		patch   map[string]any
		wantErr bool
	}{
		{"account before any movement", "p1", map[string]any{"inventory_account": "raw_materials_inventory"}, false},
		{"cost before any movement", "p1", map[string]any{"cost_price": 7.5}, false},
		{"account after a movement", "p2", map[string]any{"inventory_account": "raw_materials_inventory"}, true},
		{"cost after a movement", "p2", map[string]any{"cost_price": 7.5}, true},
		{"serial tracking after a movement", "p2", map[string]any{"track_serial_numbers": true}, true},
		{"unchanged echo after a movement", "p2", map[string]any{"inventory_account": "INVENTORY", "cost_price": 0, "track_batches": false}, false},
		{"other fields after a movement", "p2", map[string]any{"name": "x"}, false},
		{"unknown account", "p1", map[string]any{"inventory_account": "bank"}, true},
		{"rollback drops a fixed field", "p2", map[string]any{"is_rollback": true, "cost_price": 1.0}, false},
	} {
		err := svc.productOnUpdate(ctx, tc.id, tc.patch)
		if tc.wantErr != apperr.IsBadRequest(err) || (!tc.wantErr && err != nil) {
			t.Fatalf("%s: err = %v, want error %v", tc.name, err, tc.wantErr)
		}
	}

	rollback := map[string]any{"is_rollback": true, "name": "old", "cost_price": 1.0}
	if err := svc.productOnUpdate(ctx, "p2", rollback); err != nil {
		t.Fatal(err)
	}
	if _, ok := rollback["cost_price"]; ok {
		t.Fatalf("rollback kept a fixed field: %v", rollback)
	}
	if rollback["name"] != "old" {
		t.Fatalf("rollback payload = %v", rollback)
	}
}

func TestVariantOnUpdate_StockBoundFieldsFixedOnceVariantMoved(t *testing.T) {
	svc := seededCatalogService()
	ctx := context.Background()
	if err := svc.variantOnUpdate(ctx, "v1", map[string]any{"cost_price": 3.0}); !apperr.IsBadRequest(err) {
		t.Fatalf("moved variant cost: want validation error, got %v", err)
	}
	if err := svc.variantOnUpdate(ctx, "v2", map[string]any{"cost_price": 3.0, "track_batches": true}); err != nil {
		t.Fatalf("variant without movements: %v", err)
	}
	if err := svc.variantOnUpdate(ctx, "v1", map[string]any{"name": "Red"}); err != nil {
		t.Fatal(err)
	}
}

// A variant's stock rows and movements name its product: once it has moved
// stock it stays on that product, or its stock would stay under the old one.
func TestVariantOnUpdate_ProductFixedOnceVariantMoved(t *testing.T) {
	svc := seededCatalogService()
	ctx := context.Background()
	if err := svc.variantOnUpdate(ctx, "v1", map[string]any{"product_id": "p1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("moved variant to another product: want validation error, got %v", err)
	}
	if err := svc.variantOnUpdate(ctx, "v1", map[string]any{"product_id": "p2", "name": "Red"}); err != nil {
		t.Fatalf("form echoing the same product: %v", err)
	}
	if err := svc.variantOnUpdate(ctx, "v2", map[string]any{"product_id": "p1"}); err != nil {
		t.Fatalf("variant without movements: %v", err)
	}
	rollback := map[string]any{"is_rollback": true, "product_id": "p1", "name": "Old"}
	if err := svc.variantOnUpdate(ctx, "v1", rollback); err != nil {
		t.Fatal(err)
	}
	if _, kept := rollback["product_id"]; kept {
		t.Fatalf("rollback kept the product: %v", rollback)
	}

	// Moved onto a product holding stock of its own, as a new variant would be.
	svc.inventoryLookup = &stockLevelsLookup{levels: []map[string]any{
		{"product_id": "p1", "product_variant_id": nil, "quantity_on_hand": 4.0},
	}}
	if err := svc.variantOnUpdate(ctx, "v2", map[string]any{"product_id": "p1"}); !apperr.IsConflict(err) {
		t.Fatalf("variant moved onto a product's own stock: want conflict, got %v", err)
	}
}

func TestRequireUniqueBarcodes(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Mug", "barcode": "111"})
	mock.Seed("ProductVariant", map[string]any{"id": "v1", "product_id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Red", "barcode": "222"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	for _, tc := range []struct {
		name    string
		entity  string
		id      string
		data    map[string]any
		wantErr bool
	}{
		{"product keeps its own barcode", "Product", "p1", map[string]any{"barcode": "111"}, false},
		{"another product takes a product barcode", "Product", "p2", map[string]any{"barcode": "111"}, true},
		{"a product takes a variant barcode", "Product", "p2", map[string]any{"barcode": "", "barcodes": []any{"222"}}, true},
		{"a variant takes its product's barcode", "ProductVariant", "v2", map[string]any{"barcode": "111"}, true},
		{"variant keeps its own barcode", "ProductVariant", "v1", map[string]any{"barcode": "222"}, false},
		{"new code", "Product", "p2", map[string]any{"barcode": "333", "barcodes": []string{"444"}}, false},
		{"no barcode in the patch", "Product", "p2", map[string]any{"name": "x"}, false},
	} {
		err := svc.requireUniqueBarcodes(ctx, tc.entity, tc.id, "", tc.data)
		if tc.wantErr != (err != nil) {
			t.Fatalf("%s: err = %v, want error %v", tc.name, err, tc.wantErr)
		}
	}
}

// A price or cost is an amount of money: a product or variant save (entity
// API, import, bulk update) cannot set one below zero.
func TestProductAndVariantSaveRejectNegativePrices(t *testing.T) {
	ctx := context.Background()
	svc := seededCatalogService()
	for _, field := range []string{"price", "min_price", "cost_price", "msrp"} {
		if err := productOnCreate(ctx, map[string]any{"name": "Mug", field: -1.0}); !apperr.IsBadRequest(err) {
			t.Errorf("create with %s = -1: err = %v, want a validation error", field, err)
		}
		if err := svc.productOnUpdate(ctx, "p1", map[string]any{field: "-0.5"}); !apperr.IsBadRequest(err) {
			t.Errorf("update with %s = -0.5: err = %v, want a validation error", field, err)
		}
	}
	for _, field := range []string{"price", "cost_price"} {
		if err := svc.variantOnUpdate(ctx, "v2", map[string]any{field: -3}); !apperr.IsBadRequest(err) {
			t.Errorf("variant update with %s = -3: err = %v, want a validation error", field, err)
		}
	}
	// Zero, a cleared value and a positive price stay valid.
	if err := productOnCreate(ctx, map[string]any{"name": "Free sample", "price": 0.0, "min_price": nil, "msrp": 12.5}); err != nil {
		t.Fatalf("non-negative prices: %v", err)
	}
}

// A SKU is the same code whatever its case: "mug-1" clashes with "MUG-1"
// (no case-insensitive unique index, so the save checks).
func TestRequireUniqueSKU_IgnoresCase(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Mug", "sku": "MUG-1"})
	mock.Seed("Product", map[string]any{"id": "p9", "tenant_id": "t1", "company_id": "c2", "name": "Other shop", "sku": "TEA-1"})
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	for _, tc := range []struct {
		name    string
		id      string
		data    map[string]any
		wantErr bool
	}{
		{"new product, same SKU in another case", "", map[string]any{"company_id": "c1", "sku": " mug-1 "}, true},
		{"another product renamed to it", "p2", map[string]any{"sku": "Mug-1"}, true},
		{"the product keeps its own SKU", "p1", map[string]any{"sku": "mug-1"}, false},
		{"a SKU used in another company", "", map[string]any{"company_id": "c1", "sku": "tea-1"}, false},
		{"a new SKU", "", map[string]any{"company_id": "c1", "sku": "MUG-2"}, false},
		{"no SKU", "", map[string]any{"company_id": "c1", "sku": ""}, false},
		{"no SKU in the patch", "p2", map[string]any{"name": "x"}, false},
	} {
		err := svc.requireUniqueSKU(ctx, "Product", tc.id, tc.data)
		if tc.wantErr != (err != nil) {
			t.Fatalf("%s: err = %v, want error %v", tc.name, err, tc.wantErr)
		}
		if err != nil && (!apperr.IsConflict(err) || !strings.Contains(err.Error(), "a product with this SKU already exists")) {
			t.Fatalf("%s: want the SKU conflict, got %v", tc.name, err)
		}
	}
}

func TestVariantSKUMustBeUniqueWithinTheCompany(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("ProductVariant",
		map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "sku": "TEA-GREEN"},
		map[string]any{"id": "v2", "tenant_id": "t1", "company_id": "c1", "sku": "TEA-MINT"},
	)
	svc := &DefaultService{repo: crud.NewCRUDPort(mock)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := svc.variantOnUpdate(ctx, "v2", map[string]any{"sku": " tea-green "}); !apperr.IsConflict(err) {
		t.Fatalf("variant update reused another variant's SKU: %v", err)
	}
	patch := map[string]any{"sku": " tea-green "}
	if err := svc.variantOnUpdate(ctx, "v1", patch); err != nil || patch["sku"] != "tea-green" {
		t.Fatalf("variant should keep its own normalized SKU: %v, %v", patch, err)
	}
}

// Every sale of a product with a rate outside 0 to 100 percent would be
// refused at the till, so the rate is refused where it is typed.
func TestTaxRateOfProductAndVariant(t *testing.T) {
	svc, ctx := newFixesTestService(&stubCatalogEntityRepo{}, nil).(*DefaultService), fixesTestCtx()
	for _, tc := range []struct {
		rate any
		ok   bool
	}{{nil, true}, {0.0, true}, {7.5, true}, {100, true}, {-1.0, false}, {500.0, false}} {
		for where, save := range map[string]func(map[string]any) error{
			"new product":  func(data map[string]any) error { return productOnCreate(ctx, data) },
			"product edit": func(data map[string]any) error { return svc.productOnUpdate(ctx, "p1", data) },
			"variant edit": func(data map[string]any) error { return svc.variantOnUpdate(ctx, "v1", data) },
		} {
			if err := save(map[string]any{"tax_rate": tc.rate}); (err == nil) != tc.ok {
				t.Errorf("%s with tax rate %v: err = %v, want ok %v", where, tc.rate, err, tc.ok)
			}
		}
	}
}

func TestProductMinAge(t *testing.T) {
	for _, tc := range []struct {
		age any
		ok  bool
	}{{nil, true}, {0.0, true}, {18.0, true}, {21, true}, {-1.0, false}, {17.5, false}, {120.0, false}} {
		data := map[string]any{"name": "Beer", "requires_age_verification": true, "min_age": tc.age}
		if err := productOnCreate(context.Background(), data); (err == nil) != tc.ok {
			t.Errorf("min_age %v: err = %v, want ok %v", tc.age, err, tc.ok)
		}
	}
}
