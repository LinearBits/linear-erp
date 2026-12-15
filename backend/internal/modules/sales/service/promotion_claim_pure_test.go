package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestIsPGUniqueViolation(t *testing.T) {
	t.Parallel()
	err := &pgconn.PgError{Code: "23505"}
	if !pgerr.IsUniqueViolation(err) {
		t.Fatal("expected pg unique violation")
	}
	if pgerr.IsUniqueViolation(errors.New("other")) {
		t.Fatal("expected false")
	}
}

func TestAppliedPromotionEntries(t *testing.T) {
	t.Parallel()
	raw := []byte(`[{"promotion_id":"p1"},{"promotion_id":" p2 ","coupon_code":" X "},{"promotion_id":"p1"},{"promotion_id":""}]`)
	got := appliedPromotionEntries(raw)
	if len(got) != 2 || got[0].PromotionID != "p1" || got[1].PromotionID != "p2" || got[1].CouponCode != "X" {
		t.Fatalf("got %v", got)
	}
	if appliedPromotionEntries([]byte("null")) != nil {
		t.Fatal("null should return nil")
	}
	if appliedPromotionEntries([]byte("bad")) != nil {
		t.Fatal("invalid json should return nil")
	}
}

func claimTestRepo(t *testing.T) (context.Context, *testutil.MockEntityRepository) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Promotion", map[string]any{
		"id": "promo-1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "status": "active",
		"max_uses": 2.0, "current_uses": 0.0,
	})
	mock.Seed("Promotion", map[string]any{
		"id": "promo-cust", "tenant_id": "t1", "company_id": "c1", "name": "Per customer", "status": "active",
		"max_uses_per_customer": 1.0, "current_uses": 0.0,
	})
	mock.Seed("Promotion", map[string]any{
		"id": "promo-other-co", "tenant_id": "t1", "company_id": "c2", "name": "Other", "status": "active",
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	return ctx, mock
}

func promoUses(t *testing.T, ctx context.Context, repo plugincaps.CRUDPort, id string) int64 {
	t.Helper()
	row, err := repo.Get(ctx, "Promotion", id)
	if err != nil {
		t.Fatal(err)
	}
	return int64(conv.ToFloat64(row["current_uses"]))
}

func TestPromotionClaimRefusesAPausedCampaign(t *testing.T) {
	ctx, mock := claimTestRepo(t)
	repo := crud.NewCRUDPort(mock)
	if _, err := repo.Update(ctx, "Promotion", "promo-1", map[string]any{"status": "paused"}); err != nil {
		t.Fatal(err)
	}
	if err := claimSalePromotionUse(ctx, repo, "t1", "c1", "sale-1", "", "promo-1"); !apperr.IsConflict(err) {
		t.Fatalf("claim on a paused promotion: %v", err)
	}
}

// A replayed claim (resumed sale) must neither fail nor consume a second use,
// and must not rely on a unique-index violation inside the sale tx.
func TestClaimSalePromotionUse_ReplayIsIdempotent(t *testing.T) {
	ctx, mock := claimTestRepo(t)
	repo := crud.NewCRUDPort(mock)
	for i := 0; i < 3; i++ {
		if err := claimSalePromotionUse(ctx, repo, "t1", "c1", "sale-1", "", "promo-1"); err != nil {
			t.Fatalf("claim %d: %v", i, err)
		}
	}
	if got := promoUses(t, ctx, repo, "promo-1"); got != 1 {
		t.Fatalf("current_uses = %d, want 1", got)
	}
	n, _ := repo.Count(ctx, salePromotionClaimEntity, map[string]any{"sale_id": "sale-1"})
	if n != 1 {
		t.Fatalf("claims = %d, want 1", n)
	}
}

func TestClaimSalePromotionUse_Limits(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(ctx context.Context, repo plugincaps.CRUDPort)
		saleID    string
		customer  string
		promotion string
		wantCode  int
	}{
		{name: "within max uses", saleID: "s1", promotion: "promo-1"},
		{
			name: "max uses reached",
			setup: func(ctx context.Context, repo plugincaps.CRUDPort) {
				_, _ = repo.Update(ctx, "Promotion", "promo-1", map[string]any{"current_uses": 2})
			},
			saleID: "s1", promotion: "promo-1", wantCode: 409,
		},
		{name: "first use for customer", saleID: "s1", customer: "cust-1", promotion: "promo-cust"},
		{
			name: "per-customer limit reached",
			setup: func(ctx context.Context, repo plugincaps.CRUDPort) {
				if err := claimSalePromotionUse(ctx, repo, "t1", "c1", "s0", "cust-1", "promo-cust"); err != nil {
					panic(err)
				}
			},
			saleID: "s1", customer: "cust-1", promotion: "promo-cust", wantCode: 409,
		},
		{
			name: "another customer is not limited",
			setup: func(ctx context.Context, repo plugincaps.CRUDPort) {
				if err := claimSalePromotionUse(ctx, repo, "t1", "c1", "s0", "cust-1", "promo-cust"); err != nil {
					panic(err)
				}
			},
			saleID: "s1", customer: "cust-2", promotion: "promo-cust",
		},
		{name: "per-customer limit refuses a walk-in sale", saleID: "s1", promotion: "promo-cust", wantCode: 422},
		{name: "other company's promotion", saleID: "s1", promotion: "promo-other-co", wantCode: 404},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, mock := claimTestRepo(t)
			repo := crud.NewCRUDPort(mock)
			if tc.setup != nil {
				tc.setup(ctx, repo)
			}
			err := claimSalePromotionUse(ctx, repo, "t1", "c1", tc.saleID, tc.customer, tc.promotion)
			if tc.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if got := apperr.HTTPStatus(err); got != tc.wantCode {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantCode)
			}
		})
	}
}

// A void gives back every promotion/coupon use the sale took, once.
func TestReleaseSaleDiscountUses(t *testing.T) {
	ctx, mock := claimTestRepo(t)
	mock.Seed("Coupon", map[string]any{
		"id": "coupon-1", "tenant_id": "t1", "company_id": "c1", "code": "SAVE", "current_uses": 1.0,
	})
	mock.Seed(couponRedemptionEntity, map[string]any{
		"id": "red-1", "tenant_id": "t1", "company_id": "c1", "coupon_id": "coupon-1", "sale_id": "sale-v", "released": false,
	})
	repo := crud.NewCRUDPort(mock)
	if err := claimSalePromotionUse(ctx, repo, "t1", "c1", "sale-v", "", "promo-1"); err != nil {
		t.Fatal(err)
	}
	if err := releaseSaleDiscountUses(ctx, repo, "t1", "c1", "sale-v"); err != nil {
		t.Fatal(err)
	}
	if got := promoUses(t, ctx, repo, "promo-1"); got != 0 {
		t.Fatalf("promotion current_uses = %d, want 0", got)
	}
	coupon, _ := repo.Get(ctx, "Coupon", "coupon-1")
	if got := conv.ToFloat64(coupon["current_uses"]); got != 0 {
		t.Fatalf("coupon current_uses = %v, want 0", got)
	}
	// The rows stay as the record of what the sale used, marked released.
	if red, _ := repo.Get(ctx, couponRedemptionEntity, "red-1"); red == nil || red["released"] != true || red["released_at"] == nil {
		t.Fatalf("redemption after void = %+v", red)
	}
	// Second release is a no-op: the claim and redemption rows are released.
	if err := releaseSaleDiscountUses(ctx, repo, "t1", "c1", "sale-v"); err != nil {
		t.Fatal(err)
	}
	if got := promoUses(t, ctx, repo, "promo-1"); got != 0 {
		t.Fatalf("promotion current_uses after replay = %d, want 0", got)
	}
}
