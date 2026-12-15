package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type countingCRUD struct {
	plugincaps.CRUDPort
	entity string
	n      int
}

func (c *countingCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == c.entity {
		c.n++
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestStockedInvoiceLines_BatchesProductLookup(t *testing.T) {
	repo := companyRepo()
	lines := make([]invoiceStockLine, 501)
	for i := range lines {
		id := fmt.Sprintf("p%d", i)
		repo.Seed("Product", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "track_inventory": true, "product_type": "goods",
		})
		lines[i] = invoiceStockLine{ProductID: id, Quantity: 1, WarehouseID: "w1"}
	}
	inner := crud.NewCRUDPort(repo)
	counting := &countingCRUD{CRUDPort: inner, entity: "Product"}
	svc := NewService(inventoryTestDeps(counting)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	out, err := svc.stockedInvoiceLines(ctx, "c1", lines, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(lines) {
		t.Fatalf("stocked lines = %d, want %d", len(out), len(lines))
	}
	if counting.n != 2 {
		t.Fatalf("Product List calls = %d, want 2", counting.n)
	}
}

func TestInvoiceMovementsReadEveryPage(t *testing.T) {
	repo := companyRepo()
	for i := range 1001 {
		repo.Seed("StockMovement", map[string]any{
			"id": fmt.Sprintf("sm-%04d", i), "tenant_id": "t1", "company_id": "c1",
			"reference_type": invoiceStockReference, "reference_id": "inv-1", "quantity": -1.0,
		})
	}
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	movements, err := svc.invoiceMovements(ctx, scope, invoiceStockReference, "inv-1")
	if err != nil || len(movements) != 1001 {
		t.Fatalf("retrieved %d movements, err %v, want all 1001", len(movements), err)
	}
}

func TestInvoiceStockItemsResolveWarehouseOnceAndLeaveCostToPosting(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Warehouse", map[string]any{"id": "default", "tenant_id": "t1", "company_id": "c1", "is_active": true})
	counting := &countingCRUD{CRUDPort: crud.NewCRUDPort(repo), entity: "Warehouse"}
	svc := NewService(inventoryTestDeps(counting)).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	items, err := svc.invoiceStockItems(ctx, scope, []invoiceStockLine{
		{ProductID: "p1", Quantity: 2},
		{ProductID: "p2", Quantity: 3},
		{ProductID: "p3", WarehouseID: "explicit", Quantity: 4},
	}, 1)
	if err != nil || len(items) != 3 {
		t.Fatalf("prepared stock items = %+v, err %v", items, err)
	}
	if counting.n != 1 || items[0].WarehouseID != "default" || items[1].WarehouseID != "default" || items[2].WarehouseID != "explicit" {
		t.Fatalf("warehouse lookups = %d, prepared items = %+v", counting.n, items)
	}
	for _, item := range items {
		if item.UnitCostProvided || item.UnitCost != 0 || item.QuantityChange <= 0 {
			t.Fatalf("unexpected in-stock posting input = %+v", item)
		}
	}
}
