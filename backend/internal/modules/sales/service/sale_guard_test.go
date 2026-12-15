package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericSaleCreateIsRefused(t *testing.T) {
	if err := rejectGenericSaleCreate(context.Background(), map[string]any{"total": 10}); err == nil {
		t.Fatal("create must be refused")
	}

	repo := testutil.NewMockEntityRepository()
	svc := newVoidTestService(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	_, err := svc.Create(ctx, map[string]any{
		"tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "total": 10,
		"items": []any{map[string]any{"product_id": "p1"}},
	})
	if err == nil {
		t.Fatal("generic create of a sale must be refused")
	}
	rows, _, _ := repo.List(ctx, "Sale", nil, 10, 0)
	if len(rows) != 0 {
		t.Fatalf("sale rows = %#v", rows)
	}
}
