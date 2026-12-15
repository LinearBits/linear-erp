package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericCouponRedemptionWritesAreGuarded(t *testing.T) {
	if err := rejectCouponRedemptionCreate(context.Background(), map[string]any{"discount_amount": 5}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectCouponRedemptionUpdate(context.Background(), "r1", map[string]any{"released": true}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectCouponRedemptionDelete(context.Background(), "r1"); err == nil {
		t.Fatal("delete must be refused")
	}

	repo := testutil.NewMockEntityRepository()
	repo.Seed("CouponRedemption", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1",
		"coupon_id": "cp1", "discount_amount": 5.0, "released": false,
	})
	svc := newVoidTestService(t, repo).CouponRedemptions()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	if _, err := svc.Create(ctx, map[string]any{"sale_id": "s1", "coupon_id": "cp1", "discount_amount": 5}); err == nil {
		t.Fatal("generic create of a coupon redemption must be refused")
	}
	if _, err := svc.Update(ctx, "r1", map[string]any{"released": true, "discount_amount": 0}); err == nil {
		t.Fatal("generic update of a coupon redemption must be refused")
	}
	if err := svc.Delete(ctx, "r1"); err == nil {
		t.Fatal("generic delete of a coupon redemption must be refused")
	}
	row, _ := repo.Get(ctx, "CouponRedemption", "r1")
	if row["released"] != false || row["discount_amount"] != 5.0 {
		t.Fatalf("coupon redemption changed to %#v", row)
	}
}
