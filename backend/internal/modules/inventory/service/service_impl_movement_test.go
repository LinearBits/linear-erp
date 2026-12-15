package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// BWC-502: stock adjustments reject zero quantity mutations fail-closed.
func TestInventoryServiceCoverage_RejectZeroAdjustment(t *testing.T) {
	TestDefaultService_AdjustStock_RejectsZeroQuantity_BWC502(t)
}

func TestDefaultService_AdjustStock_RejectsZeroQuantity_BWC502(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), testutil.NoOpTxManager{}))
	_, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ProductID: "p1", WarehouseID: "wh1", AdjustmentType: "add", Quantity: 0,
	})
	if err == nil {
		t.Fatal("expected zero-quantity stock adjustment to be rejected")
	}
}

func TestAverageUnitCostDistinguishesFreeAndUnsetVariantCost(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 12.0})
	repo.Seed("ProductVariant",
		map[string]any{"id": "free", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": 0.0},
		map[string]any{"id": "unset", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": nil},
		map[string]any{"id": "invalid", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": "bad"},
	)
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	if cost, err := svc.averageUnitCost(ctx, "p1", "free"); err != nil || cost != 0 {
		t.Fatalf("free variant cost = %v (%v), want zero", cost, err)
	}
	if cost, err := svc.averageUnitCost(ctx, "p1", "unset"); err != nil || cost != 12 {
		t.Fatalf("unset variant cost = %v (%v), want product cost", cost, err)
	}
	if _, err := svc.averageUnitCost(ctx, "p1", "invalid"); !apperr.IsConflict(err) {
		t.Fatalf("invalid variant cost = %v, want conflict", err)
	}
}

func TestInboundCostRequiresExistingValidCostBasis(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	cmd := stockMutationCommand{ProductID: "p1", Delta: 1, UnitCost: 5}
	missing := testutil.NewMockEntityRepository()
	missingSvc := NewService(inventoryTestDeps(crud.NewCRUDPort(missing))).(*DefaultService)
	if err := missingSvc.applyInboundWeightedAverageCost(ctx, cmd); !apperr.IsNotFound(err) {
		t.Fatalf("missing product cost basis returned %v, want not found", err)
	}

	invalid := testutil.NewMockEntityRepository()
	invalid.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": math.NaN()})
	invalid.Seed("StockLevel", map[string]any{"id": "level-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 10.0})
	invalidSvc := NewService(inventoryTestDeps(crud.NewCRUDPort(invalid))).(*DefaultService)
	if err := invalidSvc.applyInboundWeightedAverageCost(ctx, cmd); !apperr.IsConflict(err) {
		t.Fatalf("invalid stored cost basis returned %v, want conflict", err)
	}

	missingCost := testutil.NewMockEntityRepository()
	missingCost.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	missingCost.Seed("StockLevel", map[string]any{"id": "level-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 10.0})
	missingCostSvc := NewService(inventoryTestDeps(crud.NewCRUDPort(missingCost))).(*DefaultService)
	// Stock that came in without a cost is valued at zero and blends in at
	// zero: 10 at 0 and 1 at 5 average 0.4545.
	if err := missingCostSvc.applyInboundWeightedAverageCost(ctx, cmd); err != nil {
		t.Fatalf("missing cost with on-hand stock returned %v, want it blended at zero", err)
	}
	if product, _ := missingCost.Get(ctx, "Product", "p1"); conv.ToFloat64(product["cost_price"]) != 0.4545 {
		t.Fatalf("cost after blending a missing cost = %v, want 0.4545", product["cost_price"])
	}

	valid := testutil.NewMockEntityRepository()
	valid.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 10.0})
	valid.Seed("StockLevel", map[string]any{"id": "level-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 10.0})
	validSvc := NewService(inventoryTestDeps(crud.NewCRUDPort(valid))).(*DefaultService)
	if err := validSvc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p1", Delta: 2, UnitCost: 20}); err != nil {
		t.Fatal(err)
	}
	product, err := valid.Get(ctx, "Product", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got := product["cost_price"].(float64); got != 11.6667 {
		t.Fatalf("weighted average cost = %v, want 11.6667", got)
	}

	for _, onHand := range []float64{0, -3} {
		zeroStock := testutil.NewMockEntityRepository()
		zeroStock.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": math.NaN()})
		zeroStock.Seed("StockLevel", map[string]any{"id": "level-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": onHand})
		zeroStockSvc := NewService(inventoryTestDeps(crud.NewCRUDPort(zeroStock))).(*DefaultService)
		if err := zeroStockSvc.applyInboundWeightedAverageCost(ctx, cmd); err != nil {
			t.Fatalf("receipt with on-hand %v returned %v", onHand, err)
		}
		product, err = zeroStock.Get(ctx, "Product", "p1")
		if err != nil || product["cost_price"] != 5.0 {
			t.Fatalf("on-hand %v cost = %v, err=%v, want 5", onHand, product["cost_price"], err)
		}
	}
}
