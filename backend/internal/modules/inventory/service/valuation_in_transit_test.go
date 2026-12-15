package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestValuationCountsStockInTransit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product",
		map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 12.0},
		map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "cost_price": 7.0})
	// 6 of p1 left w1 at 10 on a transfer still in transit; 4 stay in w1.
	// All of p2 is on its way (no stock row anywhere), shipped without a cost.
	repo.Seed("StockLevel", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 4.0})
	repo.Seed("StockTransfer",
		map[string]any{"id": "tr-1", "tenant_id": "t1", "company_id": "c1", "status": "in_transit"},
		map[string]any{"id": "tr-2", "tenant_id": "t1", "company_id": "c1", "status": "received"})
	repo.Seed("StockMovement",
		map[string]any{"id": "m1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"reference_type": "stock_transfer", "reference_id": "tr-1", "movement_type": "transfer_out", "quantity": -6.0, "unit_cost": 10.0},
		map[string]any{"id": "m2", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "warehouse_id": "w1",
			"reference_type": "stock_transfer", "reference_id": "tr-1", "movement_type": "transfer_out", "quantity": -2.0},
		map[string]any{"id": "m3", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"reference_type": "stock_transfer", "reference_id": "tr-2", "movement_type": "transfer_out", "quantity": -5.0, "unit_cost": 10.0})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	engine := NewInventoryValuationEngine(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})

	got, err := engine.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	// 4 x 12 on hand + 6 x 10 in transit; 2 x 7 of p2 in transit.
	if got.TotalValuation != 122 || len(got.Items) != 2 {
		t.Fatalf("valuation = %+v, want 122 over two products", got)
	}
	byID := map[string]types.ValuationItemDTO{}
	for _, it := range got.Items {
		byID[it.ProductID] = it
	}
	if p1 := byID["p1"]; p1.TotalQuantity != 10 || p1.TotalValuation != 108 || p1.InTransitQuantity != 6 || p1.InTransitValuation != 60 {
		t.Fatalf("p1 = %+v", p1)
	}
	if p2 := byID["p2"]; p2.TotalQuantity != 2 || p2.TotalValuation != 14 || p2.InTransitQuantity != 2 {
		t.Fatalf("p2 = %+v", p2)
	}

	warehouse, err := engine.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{TenantID: "t1", CompanyID: "c1", WarehouseID: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	if warehouse.TotalValuation != 48 {
		t.Fatalf("a warehouse's valuation = %v, want only its 4 x 12 on hand", warehouse.TotalValuation)
	}
	measured, err := engine.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{TenantID: "t1", CompanyID: "c1", ProductIDs: []string{"p1"}})
	if err != nil {
		t.Fatal(err)
	}
	if measured.TotalValuation != 48 {
		t.Fatalf("measuring a stock change = %v, want on hand only", measured.TotalValuation)
	}
}
