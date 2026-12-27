package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// stock.low follows the low stock list: an item is low when its stock over
// every warehouse reaches its reorder level, not when one warehouse's row does.
func TestStockLowCrossesOnTheItemTotal(t *testing.T) {
	cases := []struct {
		name         string
		src, dst     float64
		sellFrom     string
		qty          float64
		wantEvent    bool
		wantQuantity float64
	}{
		// 6 + 10 = 16 above the level of 5; selling 3 from the first row takes
		// that row to 3 but the item to 13: not low.
		{name: "row crosses, total does not", src: 6, dst: 10, sellFrom: "w-src", qty: 3},
		// 3 + 3 = 6; selling 2 from the second takes the item to 4: low, though
		// that row was already at or below the level.
		{name: "total crosses", src: 3, dst: 3, sellFrom: "w-dst", qty: 2, wantEvent: true, wantQuantity: 4},
		// Already low before the sale: no repeat.
		{name: "already low", src: 2, dst: 2, sellFrom: "w-src", qty: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx := transferTestService(t)
			repo.ListFilterFunc = filterInventoryList
			ds := svc.(*DefaultService)
			ds.catalogLookup = plugincaps.NewCRUDCatalogLookup(ds.deps.CRUD)
			repo.Seed("Product", map[string]any{
				"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Rice", "cost_price": 0.0, "reorder_level": 5.0,
			})
			for id, w := range map[string]string{"sl-src": "w-src", "sl-dst": "w-dst"} {
				qty := tc.src
				if w == "w-dst" {
					qty = tc.dst
				}
				repo.Seed("StockLevel", map[string]any{
					"id": id, "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": w,
					"quantity_on_hand": qty, "quantity_available": qty,
				})
			}
			var low []events.Event
			ds.deps.EventBus.Subscribe(events.StockLow, "stock-low-test", func(_ context.Context, e events.Event) error {
				low = append(low, e)
				return nil
			})
			if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
				MovementType: "sale", ReferenceID: "sale-" + tc.name,
				Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: tc.sellFrom, QuantityChange: -tc.qty}},
			}); err != nil {
				t.Fatal(err)
			}
			if !tc.wantEvent {
				if len(low) != 0 {
					t.Fatalf("stock.low published: %+v", low[0].Payload)
				}
				return
			}
			if len(low) != 1 {
				t.Fatalf("stock.low events = %d, want 1", len(low))
			}
			if got := low[0].Payload["quantity"]; got != tc.wantQuantity {
				t.Fatalf("quantity = %v, want the item total %v", got, tc.wantQuantity)
			}
			if got := low[0].Payload["warehouse_id"]; got != tc.sellFrom {
				t.Fatalf("warehouse_id = %v, want %s", got, tc.sellFrom)
			}
			if kind := low[0].Payload["entity_type"]; kind != "Product" || low[0].EntityID != "p1" {
				t.Fatalf("it is about the %v %s, want the product p1", kind, low[0].EntityID)
			}
		})
	}
}

// A warehouse with a level of its own is low by itself: the event names that
// warehouse and what it holds, once, and a warehouse without a level stays
// quiet.
func TestStockLowCrossesTheLevelOfAWarehouse(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	ds := svc.(*DefaultService)
	ds.catalogLookup = plugincaps.NewCRUDCatalogLookup(ds.deps.CRUD)
	repo.Seed("Product", map[string]any{
		"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Rice", "cost_price": 0.0, "reorder_level": 5.0,
	})
	repo.Seed("ProductWarehouseSetting", map[string]any{
		"id": "level-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-src", "reorder_level": 8.0,
	})
	for id, w := range map[string]string{"sl-src": "w-src", "sl-dst": "w-dst"} {
		repo.Seed("StockLevel", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": w,
			"quantity_on_hand": 10.0, "quantity_available": 10.0,
		})
	}
	var low []events.Event
	ds.deps.EventBus.Subscribe(events.StockLow, "stock-low-test", func(_ context.Context, e events.Event) error {
		low = append(low, e)
		return nil
	})
	for i, sale := range []types.StockUpdateItem{
		{ProductID: "p1", WarehouseID: "w-dst", QuantityChange: -3},
		{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -3},
		{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -1},
	} {
		if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
			MovementType: "sale", ReferenceID: fmt.Sprint("sale-", i), Items: []types.StockUpdateItem{sale},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(low) != 1 {
		t.Fatalf("stock.low events = %d, want 1", len(low))
	}
	if p := low[0].Payload; p["warehouse_id"] != "w-src" || p["quantity"] != 7.0 {
		t.Fatalf("stock.low = %+v, want 7 left in w-src", p)
	}
}

// Shipping a transfer moves stock into transit, still the company's: it is
// not a low-stock crossing. A sale that crosses names the item's own reorder
// quantity as what to order when no reorder rule suggests one.
func TestStockLowSkipsTransfersAndSuggestsTheReorderQuantity(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	ds := svc.(*DefaultService)
	ds.catalogLookup = plugincaps.NewCRUDCatalogLookup(ds.deps.CRUD)
	repo.Seed("Product", map[string]any{
		"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Rice", "cost_price": 0.0,
		"reorder_level": 10.0, "reorder_quantity": 24.0,
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-src", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-src",
		"quantity_on_hand": 12.0, "quantity_available": 12.0,
	})
	var low []events.Event
	ds.deps.EventBus.Subscribe(events.StockLow, "stock-low-test", func(_ context.Context, e events.Event) error {
		low = append(low, e)
		return nil
	})
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -5,
			MovementType: "transfer_out", ReferenceType: "stock_transfer", ReferenceID: "tr-1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(low) != 0 {
		t.Fatalf("shipping a transfer published stock.low: %+v", low[0].Payload)
	}
	// Received at the other warehouse: 7 + 5 = 12 again, then a sale of 3
	// takes the item to 9, below its level of 10.
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-dst", QuantityChange: 5,
			MovementType: "transfer_in", ReferenceType: "stock_transfer", ReferenceID: "tr-1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -3,
			MovementType: "sale", ReferenceType: "sale", ReferenceID: "sale-1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(low) != 1 {
		t.Fatalf("stock.low events after the sale = %d, want 1", len(low))
	}
	if got := low[0].Payload["suggested_quantity"]; got != 24.0 {
		t.Fatalf("suggested_quantity = %v, want the reorder quantity 24", got)
	}
}
