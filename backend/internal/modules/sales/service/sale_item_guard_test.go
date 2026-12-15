package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericSaleItemWritesAreGuarded(t *testing.T) {
	if err := rejectSaleItemCreate(context.Background(), map[string]any{"quantity": 2}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectSaleItemUpdate(context.Background(), "li1", map[string]any{"unit_price": 1}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectSaleItemDelete(context.Background(), "li1"); err == nil {
		t.Fatal("delete must be refused")
	}

	repo := testutil.NewMockEntityRepository()
	repo.Seed("SaleItem", map[string]any{
		"id": "li1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"quantity": 1.0, "unit_price": 10.0, "line_total": 10.0,
	})
	svc := newVoidTestService(t, repo).SaleItems()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if _, err := svc.Create(ctx, map[string]any{"sale_id": "s1", "quantity": 1, "unit_price": 10}); err == nil {
		t.Fatal("generic create of a sale line must be refused")
	}
	if _, err := svc.Update(ctx, "li1", map[string]any{"quantity": 9, "unit_price": 1}); err == nil {
		t.Fatal("generic update of a sale line must be refused")
	}
	if err := svc.Delete(ctx, "li1"); err == nil {
		t.Fatal("generic delete of a sale line must be refused")
	}
	line, _ := repo.Get(ctx, "SaleItem", "li1")
	if line["quantity"] != 1.0 || line["unit_price"] != 10.0 {
		t.Fatalf("sale line changed to %#v", line)
	}
}
