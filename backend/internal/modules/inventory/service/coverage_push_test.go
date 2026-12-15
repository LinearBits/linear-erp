package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDefaultService_ReserveStock_Validation(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(repo), events.NewBus(), testutil.NoOpTxManager{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	_, err := svc.ReserveStock(ctx, types.ReserveStockRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestDefaultService_GetStockLevel(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-get", "tenant_id": "t1", "company_id": "c1", "product_id": "p-get", "warehouse_id": "w1",
		"quantity_on_hand": 8.0, "quantity_reserved": 1.0, "quantity_available": 7.0, "reorder_point": 3.0,
	})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(repo), events.NewBus(), testutil.NoOpTxManager{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	out, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: "p-get", WarehouseID: "w1"})
	if err != nil || out == nil || out.QuantityAvailable != 7 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestDefaultService_GetStockLevelFiltersVariantBeforePaging(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		if entity == "stocklevel" && filters["product_variant_id"] != "target-variant" {
			t.Errorf("stock lookup omitted the requested variant: %v", filters)
		}
		return filterInventoryList(entity, filters, items)
	}
	for _, variant := range []string{"other-variant", "target-variant"} {
		repo.Seed("StockLevel", map[string]any{
			"id": variant, "tenant_id": "t1", "company_id": "c1", "product_id": "p-get", "warehouse_id": "w1",
			"product_variant_id": variant, "quantity_available": 7.0,
		})
	}
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(repo), events.NewBus(), testutil.NoOpTxManager{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	key := types.StockKey{ProductID: "p-get", VariantID: "target-variant", WarehouseID: "w1"}
	out, err := svc.GetStockLevel(ctx, key)
	if err != nil || out == nil || out.VariantID != key.VariantID || out.QuantityAvailable != 7 {
		t.Fatalf("stock level = %+v, err %v", out, err)
	}
}

func TestDefaultService_CRUDAccessors(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(repo), events.NewBus(), testutil.NoOpTxManager{}))
	if svc.Warehouses() == nil || svc.StockLevels() == nil || svc.Movements() == nil {
		t.Fatal("expected CRUD accessors")
	}
}

func TestDefaultService_ReleaseStockReservation_Validation(t *testing.T) {
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), testutil.NoOpTxManager{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	_, err := svc.ReleaseStockReservation(ctx, types.ReserveStockRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
