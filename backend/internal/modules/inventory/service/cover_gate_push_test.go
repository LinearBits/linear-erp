package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNormalizeWarehouseCreateAndUpdate(t *testing.T) {
	ctx := context.Background()
	if err := NormalizeWarehouseCreate(ctx, nil); err == nil {
		t.Fatal("expected nil payload error")
	}
	create := map[string]any{"name": "  Main  ", "code": "  WH1  "}
	if err := NormalizeWarehouseCreate(ctx, create); err != nil {
		t.Fatal(err)
	}
	if create["name"] != "Main" || create["code"] != "WH1" || create["is_active"] != true {
		t.Fatalf("create=%v", create)
	}
	if err := NormalizeWarehouseCreate(ctx, map[string]any{"name": "Main", "code": "WH1", "quantity_on_hand": 4}); err == nil {
		t.Fatal("a warehouse must not store on-hand quantity")
	}
	if err := NormalizeWarehouseCreate(ctx, map[string]any{"name": "Main", "code": "WH1", "status": "active"}); err == nil {
		t.Fatal("a warehouse has no status")
	}
	inactive := map[string]any{"name": "Main", "code": "WH1", "is_active": false}
	if err := NormalizeWarehouseCreate(ctx, inactive); err != nil {
		t.Fatal(err)
	}
	if inactive["is_active"] != false {
		t.Fatalf("is_active = %v", inactive["is_active"])
	}
	if err := NormalizeWarehouseCreate(ctx, map[string]any{"name": "Main"}); err == nil {
		t.Fatal("expected missing code")
	}
	if err := NormalizeWarehouseCreate(ctx, map[string]any{"code": "WH1"}); err == nil {
		t.Fatal("expected missing name")
	}

	if err := NormalizeWarehouseUpdate(ctx, nil); err == nil {
		t.Fatal("expected nil payload error")
	}
	update := map[string]any{"name": "  East  ", "code": "  E1  "}
	if err := NormalizeWarehouseUpdate(ctx, update); err != nil {
		t.Fatal(err)
	}
	if update["name"] != "East" || update["code"] != "E1" {
		t.Fatalf("update=%v", update)
	}
	if err := NormalizeWarehouseUpdate(ctx, map[string]any{"name": "   "}); err == nil {
		t.Fatal("expected blank name")
	}
	if err := NormalizeWarehouseUpdate(ctx, map[string]any{"code": "   "}); err == nil {
		t.Fatal("expected blank code")
	}
	if err := NormalizeWarehouseUpdate(ctx, map[string]any{"city": "Riyadh"}); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultService_GetWarehouseStock(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-list", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 4.0, "quantity_available": 3.0, "quantity_reserved": 1.0, "uom": "ea",
	})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(repo), events.NewBus(), testutil.NoOpTxManager{})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})

	wh, err := svc.GetWarehouseStock(ctx, types.GetWarehouseStockRequest{WarehouseID: "w1"})
	if err != nil || wh == nil || wh.Total < 1 {
		t.Fatalf("warehouse=%+v err=%v", wh, err)
	}
	if _, err := svc.GetWarehouseStock(ctx, types.GetWarehouseStockRequest{}); err == nil {
		t.Fatal("expected warehouse_id validation")
	}
}

func TestDefaultService_stockHelpersEarlyReturn(t *testing.T) {
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), testutil.NoOpTxManager{})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{}); err != nil {
		t.Fatal(err)
	}
	if total, err := svc.totalOnHand(ctx, "p-missing", ""); err != nil || total != 0 {
		t.Fatalf("total=%v err=%v", total, err)
	}
}

type countingOnHandCRUD struct {
	plugincaps.CRUDPort
	listForUpdate []string
	sums          []string
}

func (c *countingOnHandCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	c.listForUpdate = append(c.listForUpdate, entity)
	return c.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func (c *countingOnHandCRUD) Sum(ctx context.Context, entity, column string, filters map[string]any) (float64, error) {
	c.sums = append(c.sums, entity+"."+column)
	return c.CRUDPort.Sum(ctx, entity, column, filters)
}

func TestApplyInboundWeightedAverageCost_SumsOnHandWithoutLockingLevels(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 2.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-a", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-a", "quantity_on_hand": 10.0,
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-b", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w-b", "quantity_on_hand": 5.0,
	})
	counting := &countingOnHandCRUD{CRUDPort: crud.NewCRUDPort(repo)}
	svc := NewService(inventoryTestDeps(counting)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{
		ProductID: "p1", Delta: 5, UnitCost: 4,
	}); err != nil {
		t.Fatal(err)
	}
	for _, entity := range counting.listForUpdate {
		if entity == "StockLevel" {
			t.Fatalf("weighted-average costing locked StockLevel rows: %v", counting.listForUpdate)
		}
	}
	foundSum := false
	for _, s := range counting.sums {
		if s == "StockLevel.quantity_on_hand" {
			foundSum = true
		}
	}
	if !foundSum {
		t.Fatalf("expected one StockLevel on-hand SUM, got %v", counting.sums)
	}
	row, _ := repo.Get(ctx, "Product", "p1")
	if got := conv.ToFloat64(row["cost_price"]); got != 2.5 {
		t.Fatalf("cost_price = %v, want 2.5 (15@2 + 5@4)", got)
	}
}
