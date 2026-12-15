package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Stock that comes back (a void, a return, a transfer rollback) is accepted
// for a product or variant archived after it was sold: its cost basis is
// found and kept. A product that does not exist is still refused.
func TestApplyInboundWeightedAverageCost_AcceptsArchivedItems(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product",
		map[string]any{"id": "p-arch", "tenant_id": "t1", "company_id": "c1", "cost_price": 2.0, "archived": true},
		map[string]any{"id": "p-style", "tenant_id": "t1", "company_id": "c1", "cost_price": 1.0, "archived": true},
	)
	repo.Seed("ProductVariant", map[string]any{
		"id": "v-arch", "product_id": "p-style", "tenant_id": "t1", "company_id": "c1", "cost_price": 3.0, "archived": true,
	})
	repo.Seed("StockLevel",
		map[string]any{"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p-arch", "warehouse_id": "w-a", "quantity_on_hand": 10.0},
		map[string]any{"id": "sl-2", "tenant_id": "t1", "company_id": "c1", "product_id": "p-style", "product_variant_id": "v-arch", "warehouse_id": "w-a", "quantity_on_hand": 4.0},
	)
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})

	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p-arch", Delta: 5, UnitCost: 2}); err != nil {
		t.Fatalf("archived product: %v", err)
	}
	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p-style", VariantID: "v-arch", Delta: 4, UnitCost: 5}); err != nil {
		t.Fatalf("archived variant of an archived product: %v", err)
	}
	rows, _, err := repo.List(ctx, "ProductVariant", map[string]any{"id": "v-arch", "include_archived": true}, 1, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("variant row: %v %v", rows, err)
	}
	if got := conv.ToFloat64(rows[0]["cost_price"]); got != 4 {
		t.Fatalf("variant cost_price = %v, want 4 (4@3 + 4@5)", got)
	}
	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p-gone", Delta: 1, UnitCost: 2}); !apperr.IsNotFound(err) {
		t.Fatalf("missing product: err = %v, want not found", err)
	}
}

// A movement of an archived item is still listed by its name.
func TestStockProductNames_IncludesArchivedItems(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{"id": "p-arch", "tenant_id": "t1", "company_id": "c1", "name": "Old Kettle", "archived": true})
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	names, err := svc.stockProductNames(ctx, []stockMutationCommand{{ProductID: "p-arch"}})
	if err != nil {
		t.Fatal(err)
	}
	if names["p-arch"] != "Old Kettle" {
		t.Fatalf("names = %v", names)
	}
}

// Goods a credit note brings back are accepted for an archived product; an
// invoice still cannot issue one.
func TestStockedInvoiceLines_ArchivedProductOnlyInbound(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{
		"id": "p-arch", "tenant_id": "t1", "company_id": "c1", "track_inventory": true, "product_type": "goods", "archived": true,
	})
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	lines := []invoiceStockLine{{ProductID: "p-arch", Quantity: 1, WarehouseID: "w1"}}
	if out, err := svc.stockedInvoiceLines(ctx, "c1", lines, true); err != nil || len(out) != 1 {
		t.Fatalf("inbound: %v %v", out, err)
	}
	if _, err := svc.stockedInvoiceLines(ctx, "c1", lines, false); err == nil {
		t.Fatal("an invoice issued an archived product")
	}
}

// Stock that came in without a cost blends in at zero: a receipt of an item
// whose stored cost is empty is accepted, not refused for a missing basis.
func TestApplyInboundWeightedAverageCost_BlendsStockWithoutACostAtZero(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{"id": "p-nocost", "tenant_id": "t1", "company_id": "c1", "cost_price": nil})
	repo.Seed("StockLevel", map[string]any{"id": "sl-n", "tenant_id": "t1", "company_id": "c1", "product_id": "p-nocost", "warehouse_id": "w-a", "quantity_on_hand": 5.0})
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})

	if err := svc.applyInboundWeightedAverageCost(ctx, stockMutationCommand{ProductID: "p-nocost", Delta: 5, UnitCost: 8}); err != nil {
		t.Fatalf("receipt of an item stocked without a cost: %v", err)
	}
	row, err := repo.Get(ctx, "Product", "p-nocost")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.ToFloat64(row["cost_price"]); got != 4 {
		t.Fatalf("cost_price = %v, want 4 (5 at 0 and 5 at 8)", got)
	}
}
