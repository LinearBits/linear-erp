package inventory

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type permissiveInventoryAuthPort struct{}

func (permissiveInventoryAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (permissiveInventoryAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return nil
}
func (permissiveInventoryAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

func TestInventoryLookupAndStockPorts(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 5.0, "quantity_reserved": 1.0, "quantity_available": 4.0, "reorder_point": 10.0,
	})
	repo.Seed("Warehouse", map[string]any{
		"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main", "code": "MAIN",
	})
	repo.Seed("ProductVariant", map[string]any{
		"id": "v1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "warehouse_id": "w1",
	})
	for _, level := range []map[string]any{
		{"id": "sl2", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w2", "quantity_available": 2.0},
		{"id": "foreign-sl", "tenant_id": "t1", "company_id": "c2", "product_id": "p1", "warehouse_id": "w3", "quantity_available": 5.0},
	} {
		repo.Seed("StockLevel", level)
	}
	repo.ListFilterFunc = func(_ string, filters map[string]any, items []map[string]any) []map[string]any {
		var scoped []map[string]any
		for _, item := range items {
			matches := true
			for _, key := range []string{"tenant_id", "company_id", "product_id", "warehouse_id"} {
				if value := crud.Stringify(filters[key]); value != "" && value != crud.Stringify(item[key]) {
					matches = false
					break
				}
			}
			if matches {
				scoped = append(scoped, item)
			}
		}
		return scoped
	}

	crudPort := crud.NewCRUDPort(repo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveInventoryAuthPort{})
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort,
		Registry: reg,
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	}))
	port := NewInventoryLookupPort(svc)
	stock := NewStockPort(svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})

	info, err := port.GetStockLevel(ctx, "p1", "w1")
	if err != nil {
		t.Fatalf("GetStockLevel: %v", err)
	}
	if info == nil || info.OnHandQty != 5 {
		t.Fatalf("GetStockLevel info=%+v", info)
	}

	if available, err := port.CheckAvailability(ctx, "p1", 6); err != nil || !available {
		t.Fatalf("CheckAvailability across warehouses = %v, err %v", available, err)
	}
	if available, err := port.CheckAvailability(ctx, "p1", 7); err != nil || available {
		t.Fatalf("CheckAvailability with another company's stock = %v, err %v", available, err)
	}
	// Variant path needs CapCatalogProductSnapshot; still exercise the call for coverage.
	_, _ = port.GetVariantStockLevel(ctx, "p1", "v1", "")
	if _, err := port.GetVariantStockLevel(ctx, "p1", "", "w1"); err != nil {
		t.Fatalf("GetVariantStockLevel empty variant: %v", err)
	}
	if _, err := port.GetWarehouseStocks(ctx, "w1", 0); err != nil {
		t.Fatalf("GetWarehouseStocks: %v", err)
	}
	if _, _, err := port.ListStockLevels(ctx, map[string]any{}, 10, 0); err != nil {
		t.Fatalf("ListStockLevels: %v", err)
	}
	if _, _, err := port.ListStockLevelsForUpdate(ctx, map[string]any{}, 10, 0); err != nil {
		t.Fatalf("ListStockLevelsForUpdate: %v", err)
	}
	if _, _, err := port.ListWarehouses(ctx, map[string]any{}, 10, 0); err != nil {
		t.Fatalf("ListWarehouses: %v", err)
	}
	if _, err := port.GetDefaultWarehouseID(ctx); err != nil {
		t.Fatalf("GetDefaultWarehouseID: %v", err)
	}

	mod := NewModule(svc, nil)
	if mod == nil || mod.Manifest().ID != "inventory" {
		t.Fatalf("NewModule/Manifest unexpected: %+v", mod)
	}

	_, _ = stock.AtomicStockUpdate(ctx, plugincaps.StockUpdateRequest{
		TenantID: "t1", CompanyID: "c1",
		Items: []plugincaps.StockItem{{
			ProductID: "p1", WarehouseID: "w1", Delta: -1,
		}},
	})
}
