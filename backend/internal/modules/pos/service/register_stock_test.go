package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type registerStockInventory struct {
	plugincaps.InventoryLookupPort
	levels []map[string]any
}

func (r registerStockInventory) ListStockLevels(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for _, l := range r.levels {
		if l["warehouse_id"] == filters["warehouse_id"] {
			out = append(out, l)
		}
	}
	return out, int64(len(out)), nil
}

func (registerStockInventory) ListWarehouses(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "wh-first"}}, 1, nil
}

type registerStockCatalog struct {
	plugincaps.CatalogLookupPort
}

func (registerStockCatalog) ListVariantRecords(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return []map[string]any{{"id": "v1", "product_id": "p-var"}}, 1, nil
}

// The terminal shows the stock of the register's warehouse, per variant for
// a product with variants, and knows which products need a variant.
func TestApplyRegisterStock(t *testing.T) {
	s := &DefaultService{
		inventoryLookup: registerStockInventory{levels: []map[string]any{
			{"product_id": "p-plain", "warehouse_id": "wh-reg", "quantity_on_hand": 4.0},
			{"product_id": "p-plain", "warehouse_id": "wh-other", "quantity_on_hand": 50.0},
			{"product_id": "p-var", "product_variant_id": "v1", "warehouse_id": "wh-reg", "quantity_on_hand": 2.0},
			{"product_id": "p-plain", "warehouse_id": "wh-first", "quantity_on_hand": 9.0},
		}},
		catalogLookup: registerStockCatalog{},
	}
	resolved := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t", CompanyID: "c"}}
	payload := types.PosInitPayload{
		Register: &types.Register{WarehouseID: "wh-reg"},
		Products: []types.Product{{Product: catalogrow.Product{BaseModel: store.BaseModel{ID: "p-plain"}}}, {Product: catalogrow.Product{BaseModel: store.BaseModel{ID: "p-var"}}}},
		Variants: []types.ProductVariant{{ProductVariant: catalogrow.ProductVariant{BaseModel: store.BaseModel{ID: "v1"}, ProductID: "p-var"}}},
	}
	if err := s.applyRegisterStock(context.Background(), resolved, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.StockWarehouseID != "wh-reg" {
		t.Fatalf("stock warehouse = %q", payload.StockWarehouseID)
	}
	if got := payload.Products[0]; got.StockQuantity != 4 || got.HasVariants {
		t.Fatalf("plain product = %+v", got)
	}
	if got := payload.Products[1]; got.StockQuantity != 2 || !got.HasVariants {
		t.Fatalf("variant product = %+v", got)
	}
	if payload.Variants[0].StockQuantity != 2 {
		t.Fatalf("variant stock = %v", payload.Variants[0].StockQuantity)
	}

	// A register without a warehouse sells from the company's first one.
	payload.Register = &types.Register{}
	if err := s.applyRegisterStock(context.Background(), resolved, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.StockWarehouseID != "wh-first" || payload.Products[0].StockQuantity != 9 {
		t.Fatalf("fallback warehouse %q stock %v", payload.StockWarehouseID, payload.Products[0].StockQuantity)
	}
}

// inLimitedInventory and inLimitedCatalog refuse an $in list longer than the
// entity filter accepts (500 values), as the real repository does.
type inLimitedInventory struct{ plugincaps.InventoryLookupPort }

func (inLimitedInventory) ListStockLevels(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	ids := filters["product_id"].(map[string]any)["$in"].([]string)
	if len(ids) > 500 {
		return nil, 0, fmt.Errorf("invalid $in value for product_id: exceeds 500 values")
	}
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{"product_id": id, "warehouse_id": "wh-reg", "quantity_on_hand": 1.0})
	}
	return out, int64(len(out)), nil
}

type inLimitedCatalog struct{ plugincaps.CatalogLookupPort }

func (inLimitedCatalog) ListVariantRecords(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if ids := filters["product_id"].(map[string]any)["$in"].([]string); len(ids) > 500 {
		return nil, 0, fmt.Errorf("invalid $in value for product_id: exceeds 500 values")
	}
	return nil, 0, nil
}

// The init payload's 50 products and the products of its 500 variants can
// name more than 500 products; the stock read must not fail the till's start.
func TestApplyRegisterStock_ManyProducts(t *testing.T) {
	s := &DefaultService{inventoryLookup: inLimitedInventory{}, catalogLookup: inLimitedCatalog{}}
	resolved := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t", CompanyID: "c"}}
	payload := types.PosInitPayload{Register: &types.Register{WarehouseID: "wh-reg"}}
	for i := 0; i < 50; i++ {
		payload.Products = append(payload.Products, types.Product{Product: catalogrow.Product{BaseModel: store.BaseModel{ID: fmt.Sprintf("p-%d", i)}}})
	}
	for i := 50; i < 550; i++ {
		payload.Variants = append(payload.Variants, types.ProductVariant{ProductVariant: catalogrow.ProductVariant{
			BaseModel: store.BaseModel{ID: fmt.Sprintf("v-%d", i)}, ProductID: fmt.Sprintf("p-%d", i),
		}})
	}
	if err := s.applyRegisterStock(context.Background(), resolved, &payload); err != nil {
		t.Fatalf("applyRegisterStock over 550 products: %v", err)
	}
	if payload.Products[49].StockQuantity != 1 {
		t.Fatalf("stock of the last product = %v", payload.Products[49].StockQuantity)
	}
}
