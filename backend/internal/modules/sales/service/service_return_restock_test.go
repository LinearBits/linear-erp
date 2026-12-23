package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TestBuildReturnLines_RestockIntoTheSaleLineWarehouse: a sale line that left
// from its own warehouse goes back there; other lines go back to the sale's.
func TestBuildReturnLines_RestockIntoTheSaleLineWarehouse(t *testing.T) {
	sale := map[string]any{"items": []any{
		map[string]any{"product_id": "p1", "quantity": 1.0, "warehouse_id": "w-front"},
		map[string]any{"product_id": "p2", "variant_id": "v2", "quantity": 1.0, "warehouse_id": "w-back"},
		map[string]any{"product_id": "p3", "quantity": 1.0},
	}}
	req := []ProcessReturnItem{{ProductID: "p1"}, {ProductID: "p2", VariantID: "v2"}, {ProductID: "p3"}}
	validated := []plugincaps.ValidatedReturnItem{
		{RequestIndex: 0, ProductID: "p1", Quantity: 1},
		{RequestIndex: 1, ProductID: "p2", VariantID: "v2", Quantity: 1},
		{RequestIndex: 2, ProductID: "p3", Quantity: 1},
	}
	items, restock := buildReturnLines(req, validated, sale, nil, saleLineWarehouses(sale, nil), "w-sale")
	want := []string{"w-front", "w-back", "w-sale"}
	if len(restock) != len(want) {
		t.Fatalf("restock lines = %d, want %d", len(restock), len(want))
	}
	for i, w := range want {
		if restock[i].WarehouseID != w {
			t.Errorf("restock line %d warehouse = %q, want %q", i, restock[i].WarehouseID, w)
		}
		if got := items[i].(map[string]any)["warehouse_id"]; got != w {
			t.Errorf("return line %d warehouse_id = %v, want %q", i, got, w)
		}
	}
}

// A line sold without its own warehouse goes back where its stock movement
// took it from, not into another line's warehouse.
func TestSaleLineWarehouses_LineWithoutAWarehouseFollowsItsMovement(t *testing.T) {
	sale := map[string]any{"items": []any{
		map[string]any{"product_id": "pA", "quantity": 1.0, "warehouse_id": ""},
		map[string]any{"product_id": "pB", "quantity": 1.0, "warehouse_id": "w-back"},
	}}
	movements := []map[string]any{
		{"product_id": "pB", "warehouse_id": "w-back", "quantity": -1.0},
		{"product_id": "pA", "warehouse_id": "w-register", "quantity": -1.0},
		{"product_id": "pV", "product_variant_id": "v1", "warehouse_id": "w-variant", "quantity": -1.0},
	}
	got := saleLineWarehouses(sale, movements)
	for key, want := range map[string]string{
		saleStockLineKey("pA", ""):   "w-register",
		saleStockLineKey("pB", ""):   "w-back",
		saleStockLineKey("pV", "v1"): "w-variant",
	} {
		if got[key] != want {
			t.Errorf("%s goes back to %q, want %q", key, got[key], want)
		}
	}
	req := []ProcessReturnItem{{ProductID: "pA"}}
	validated := []plugincaps.ValidatedReturnItem{{RequestIndex: 0, ProductID: "pA", Quantity: 1}}
	if _, restock := buildReturnLines(req, validated, sale, nil, got, "w-back"); len(restock) != 1 || restock[0].WarehouseID != "w-register" {
		t.Fatalf("restock = %#v, want pA back into w-register", restock)
	}
}
