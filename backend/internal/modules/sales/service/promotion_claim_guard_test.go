package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericSalePromotionClaimWritesAreGuarded(t *testing.T) {
	if err := rejectSalePromotionClaimCreate(context.Background(), map[string]any{"released": false}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectSalePromotionClaimUpdate(context.Background(), "c1", map[string]any{"released": true}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectSalePromotionClaimDelete(context.Background(), "c1"); err == nil {
		t.Fatal("delete must be refused")
	}

	repo := testutil.NewMockEntityRepository()
	repo.Seed("SalePromotionClaim", map[string]any{
		"id": "c1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"promotion_id": "p1", "released": false,
	})
	svc := newVoidTestService(t, repo).SalePromotionClaims()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if _, err := svc.Create(ctx, map[string]any{"sale_id": "s1", "promotion_id": "p1", "released": false}); err == nil {
		t.Fatal("generic create of a promotion claim must be refused")
	}
	if _, err := svc.Update(ctx, "c1", map[string]any{"released": true}); err == nil {
		t.Fatal("generic update of a promotion claim must be refused")
	}
	if err := svc.Delete(ctx, "c1"); err == nil {
		t.Fatal("generic delete of a promotion claim must be refused")
	}
	claim, _ := repo.Get(ctx, "SalePromotionClaim", "c1")
	if claim["released"] != false || claim["promotion_id"] != "p1" {
		t.Fatalf("promotion claim changed to %#v", claim)
	}
}
