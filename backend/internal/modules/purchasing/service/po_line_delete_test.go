package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDraftPurchaseOrderKeepsItsLastLine(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("PurchaseOrder", map[string]any{"id": "po1", "tenant_id": "t1", "company_id": "c1", "status": "draft"})
	repo.Seed("PurchaseOrderItem",
		map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po1", "product_id": "p1", "quantity": 1.0, "unit_price": 10.0},
		map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po1", "product_id": "p2", "quantity": 1.0, "unit_price": 5.0})
	port := crud.NewCRUDPort(repo)
	h := purchaseOrderHooks{port: port}

	if err := h.beforeLineDelete(ctx, "l1"); err != nil {
		t.Fatalf("removing one of two lines: %v", err)
	}
	if _, err := port.Delete(ctx, "PurchaseOrderItem", "l1"); err != nil {
		t.Fatal(err)
	}
	err := h.beforeLineDelete(ctx, "l2")
	if err == nil || !strings.Contains(err.Error(), "at least one line") {
		t.Fatalf("removing the last line of a draft = %v, want refused", err)
	}
}
