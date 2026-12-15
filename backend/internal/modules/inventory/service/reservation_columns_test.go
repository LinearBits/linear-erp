package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// realStockLevelColumns mirrors stock_levels (backend/db/migrations).
// MockEntityRepository accepts any key, so the test checks the update payload
// against the real columns (StockLevel.UOM is not one).
var realStockLevelColumns = map[string]bool{
	"id": true, "company_id": true, "tenant_id": true, "product_id": true,
	"product_variant_id": true, "warehouse_id": true,
	"raw_payload": true, "updated_at": true, "deleted_at": true,
	"created_by_id": true, "created_by": true, "is_sample": true,
	"last_counted_at": true, "quantity_reserved": true, "quantity_on_hand": true,
	"quantity_available": true, "bin_location": true, "created_at": true, "version": true,
	"is_system": true, "is_active": true, "archived": true, "archived_at": true,
	"archived_by_id": true, "archive_reason": true,
}

type stockLevelColumnCheckingCRUD struct {
	plugincaps.CRUDPort
	t *testing.T
}

func (c stockLevelColumnCheckingCRUD) Update(
	ctx context.Context, entity string, id string, payload map[string]any,
) (map[string]any, error) {
	if entity == "StockLevel" {
		for k := range payload {
			if !realStockLevelColumns[k] {
				c.t.Fatalf("StockLevel update payload has key %q, which is not a real database column", k)
			}
		}
	}
	return c.CRUDPort.Update(ctx, entity, id, payload)
}

// ReserveStock/ReleaseStockReservation persist the stock level quantities
// with real stock_levels columns only.
func TestMutateReservation_StockLevelUpdateUsesRealColumns(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := testutil.NewMockEntityRepository()
	seedStockLevels(t, mockRepo, testStockLevel("sl-1", 10))
	checked := stockLevelColumnCheckingCRUD{CRUDPort: crud.NewCRUDPort(mockRepo), t: t}
	svc := NewService(inventoryTestDepsWith(checked, events.NewBus(), &stubInventoryTxManager{}))

	if _, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 4, ReservationID: "cart-1",
	}); err != nil {
		t.Fatalf("reserve stock failed: %v", err)
	}

	level := mockStockLevel(t, mockRepo, "sl-1")
	if level.QuantityReserved != 4.0 {
		t.Fatalf("expected reserved=4, got %v", level.QuantityReserved)
	}
	if level.QuantityAvailable != 6.0 {
		t.Fatalf("expected available=6, got %v", level.QuantityAvailable)
	}

	if _, err := svc.ReleaseStockReservation(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 4, ReservationID: "cart-1",
	}); err != nil {
		t.Fatalf("release stock reservation failed: %v", err)
	}
	if level := mockStockLevel(t, mockRepo, "sl-1"); level.QuantityReserved != 0.0 {
		t.Fatalf("expected reserved=0 after release, got %v", level.QuantityReserved)
	}
}

// A variant line moves the variant's own stock row, never the product's.
func TestAtomicStockUpdate_VariantDeltaMovesWarehouseQuantity(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := testutil.NewMockEntityRepository()
	mockRepo.ListFilterFunc = filterInventoryList
	mockRepo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	mockRepo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	mockRepo.Seed("ProductVariant", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1"})
	mockRepo.Seed("StockLevel", map[string]any{
		"id": "sl-v1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "product_variant_id": "v1", "warehouse_id": "w1",
		"quantity_on_hand": 10.0, "quantity_available": 10.0, "quantity_reserved": 0.0,
	})
	repo := crud.NewCRUDPort(mockRepo)
	svc := NewService(inventoryTestDepsWith(repo, events.NewBus(), &stubInventoryTxManager{}))

	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items: []types.StockUpdateItem{
			{
				ProductID: "p1", WarehouseID: "w1", VariantID: "v1",
				QuantityChange: -3, MovementType: "sale", ReferenceType: "sale", ReferenceID: "sale-1",
			},
		},
	})
	if err != nil {
		t.Fatalf("atomic stock update for variant failed: %v", err)
	}
	levels, _, err := repo.List(ctx, "StockLevel", map[string]any{"product_id": "p1", "warehouse_id": "w1"}, 10, 0)
	if err != nil || len(levels) != 1 {
		t.Fatalf("stock levels = %v (%v), want the variant's row only", levels, err)
	}
	if got := conv.ToFloat64(levels[0]["quantity_on_hand"]); got != 7.0 {
		t.Fatalf("expected variant quantity_on_hand=7, got %v", got)
	}
	if got := conv.ToFloat64(levels[0]["quantity_available"]); got != 7.0 {
		t.Fatalf("expected variant quantity_available=7, got %v", got)
	}
}

// A sale made before the product got variants is voided or returned onto the
// product's own row; anything new on that product must name a variant.
func TestAtomicStockUpdate_VoidOfASaleBeforeVariantsReturnsToTheProductRow(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mockRepo := testutil.NewMockEntityRepository()
	mockRepo.ListFilterFunc = filterInventoryList
	mockRepo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	mockRepo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 4.0})
	mockRepo.Seed("ProductVariant", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1"})
	mockRepo.Seed("StockLevel", map[string]any{
		"id": "sl-p1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 0.0, "quantity_available": 0.0, "quantity_reserved": 0.0,
	})
	repo := crud.NewCRUDPort(mockRepo)
	svc := NewService(inventoryTestDepsWith(repo, events.NewBus(), &stubInventoryTxManager{}))

	for _, movement := range []string{"void_reversal", "return_restock"} {
		if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{Items: []types.StockUpdateItem{{
			ProductID: "p1", WarehouseID: "w1", QuantityChange: 1, UnitCost: 4,
			MovementType: movement, ReferenceType: "sale", ReferenceID: "sale-" + movement,
		}}}); err != nil {
			t.Fatalf("%s onto the product row: %v", movement, err)
		}
	}
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{Items: []types.StockUpdateItem{{
		ProductID: "p1", WarehouseID: "w1", QuantityChange: -1, MovementType: "sale", ReferenceType: "sale", ReferenceID: "sale-new",
	}}}); err == nil {
		t.Fatal("a new sale of the product with no variant was accepted")
	}
}
