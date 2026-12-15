package inventory

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestInventoryLookupPort_ValueInventory(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	// 4 on hand in one warehouse, 6 in another, at a moving average of 16.
	repo.Seed("StockLevel", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 4.0})
	repo.Seed("StockLevel", map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w2", "quantity_on_hand": 6.0})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 16.0})
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveInventoryAuthPort{})
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg, EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}))

	valuer, ok := NewInventoryLookupPort(svc).(plugincaps.InventoryValuationPort)
	if !ok {
		t.Fatal("inventory.lookup provider must implement InventoryValuationPort")
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	got, err := valuer.ValueInventory(ctx, "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	// On hand at the moving average cost (what COGS is relieved at): 10 units worth 160.
	if got.Method != "weighted_average" || len(got.Items) != 1 || got.Items[0].Quantity != 10 || got.Items[0].Value != 160 {
		t.Fatalf("valuation = %+v", got)
	}
}

func TestInventoryValuationDistinguishesFreeAndUnsetVariantCost(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 16.0})
	repo.Seed("ProductVariant",
		map[string]any{"id": "free", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": 0.0},
		map[string]any{"id": "paid", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": 20.0},
		map[string]any{"id": "unset", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": nil},
	)
	repo.Seed("StockLevel",
		map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "free", "quantity_on_hand": 2.0},
		map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "paid", "quantity_on_hand": 3.0},
		map[string]any{"id": "l3", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "unset", "quantity_on_hand": 1.0},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	engine := service.NewInventoryValuationEngine(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	got, err := engine.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{TenantID: "t1", CompanyID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalValuation != 76 || len(got.Items) != 1 || got.Items[0].TotalQuantity != 6 || got.Items[0].TotalValuation != 76 {
		t.Fatalf("valuation = %+v, want 2 free + 3 at 20 + 1 at product cost 16", got)
	}
}
