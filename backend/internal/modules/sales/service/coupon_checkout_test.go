package service

import (
	"context"
	"math"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func couponApplyFixture(t *testing.T) (context.Context, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Coupon", map[string]any{
		"id": "cp1", "tenant_id": "t1", "company_id": "c1", "code": "SAVE10",
		"status": "Active", "discount_type": "percentage", "discount_value": 10.0,
		"current_uses": 0.0, "max_uses": 5.0,
	})
	repo.Seed("Coupon", map[string]any{
		"id": "cp-other", "tenant_id": "t1", "company_id": "c2", "code": "OTHER", "status": "active",
		"discount_type": "fixed_amount", "discount_value": 5.0,
	})
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	return ctx, repo
}

// TestRedeemSaleCoupon covers checkout consuming the sale's coupon inside the
// sale transaction: one use per sale (a resumed sale consumes nothing more),
// the usage limit, eligibility, other companies' coupons and codes that are not
// coupons.
func TestRedeemSaleCoupon(t *testing.T) {
	cases := []struct {
		name        string
		coupon      map[string]any
		priorSales  []string // sales (same customer) that already redeemed it
		code        string
		customer    string
		applied     float64 // the verified coupon discount
		wantStatus  int
		wantUses    float64
		wantRedeems int
	}{
		{name: "redeems one use", code: "SAVE10", customer: "cust-1", applied: 10, wantUses: 1, wantRedeems: 1},
		{name: "code is trimmed", code: "  SAVE10 ", applied: 10, wantUses: 1, wantRedeems: 1},
		{name: "not a coupon (promotion code) is ignored", code: "PROMO-ONLY", applied: 10, wantUses: 0, wantRedeems: 0},
		{name: "no code", code: "", applied: 10, wantUses: 0, wantRedeems: 0},
		{name: "usage limit reached", coupon: map[string]any{"current_uses": 5.0}, code: "SAVE10", applied: 10, wantStatus: 409, wantUses: 5},
		{name: "no verified discount consumes nothing", code: "SAVE10", applied: 0, wantUses: 0, wantRedeems: 0},
		{name: "expired", coupon: map[string]any{"valid_to": "2020-01-01"}, code: "SAVE10", applied: 10, wantStatus: 422},
		{name: "another company's coupon is not usable", code: "OTHER", applied: 10, wantUses: 0, wantRedeems: 0},
		{name: "inactive coupon", coupon: map[string]any{"status": "inactive"}, code: "SAVE10", applied: 10, wantStatus: 422},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, repo := couponApplyFixture(t)
			row, _ := repo.Get(ctx, "Coupon", "cp1")
			for k, v := range tc.coupon {
				row[k] = v
			}
			if len(tc.priorSales) > 0 {
				row["current_uses"] = float64(len(tc.priorSales))
			}
			repo.Seed("Coupon", row)
			for i, sale := range tc.priorSales {
				repo.Seed(couponRedemptionEntity, map[string]any{
					"id": "red-" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1",
					"coupon_id": "cp1", "sale_id": sale, "customer_id": tc.customer, "discount_amount": 10.0, "released": false,
				})
			}
			port := crud.NewCRUDPort(repo)
			svc := &DefaultService{}
			p := saleParams{
				SaleID: "sale-new", TenantID: "t1", CompanyID: "c1", CustomerID: tc.customer,
				CouponCode: tc.code, CouponApplied: tc.applied,
			}
			err := svc.redeemSaleCoupon(ctx, port, p)
			if tc.wantStatus != 0 {
				if got := apperr.HTTPStatus(err); got != tc.wantStatus {
					t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantStatus)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			// A resumed sale must not consume a second use.
			if err == nil {
				if err := svc.redeemSaleCoupon(ctx, port, p); err != nil {
					t.Fatalf("resume: %v", err)
				}
			}
			stored, _ := repo.Get(ctx, "Coupon", "cp1")
			if got := conv.ToFloat64(stored["current_uses"]); tc.wantUses != 0 && got != tc.wantUses {
				t.Fatalf("current_uses = %v, want %v", got, tc.wantUses)
			}
			redeemed, _, _ := repo.List(ctx, couponRedemptionEntity, map[string]any{"coupon_id": "cp1"}, 50, 0)
			if len(redeemed) != tc.wantRedeems {
				t.Fatalf("redemptions = %d, want %d", len(redeemed), tc.wantRedeems)
			}
			if tc.wantStatus == 0 && tc.wantRedeems > len(tc.priorSales) {
				newRow, _, _ := repo.List(ctx, couponRedemptionEntity, map[string]any{"sale_id": "sale-new"}, 5, 0)
				if len(newRow) != 1 || conv.ToFloat64(newRow[0]["discount_amount"]) != 10 {
					t.Fatalf("new redemption = %+v", newRow)
				}
			}
		})
	}
}

// TestVerifiedSaleCouponDiscount: the coupon authorizes the discount the
// server computes for it (10% of the subtotal after line discounts here), plus
// one minor unit; the client's own figure can only lower it, and anything
// beyond stays a manual discount.
func TestVerifiedSaleCouponDiscount(t *testing.T) {
	d := func(v float64) *decimal.Decimal { x := decimal.NewFromFloat(v); return &x }
	cases := []struct {
		name          string
		code          string
		coupon        map[string]any
		lineDiscounts float64
		unexplained   float64
		client        *decimal.Decimal
		want          float64
	}{
		{name: "no coupon", code: "", unexplained: 10, want: 0},
		{name: "promotion code, not a coupon", code: "PROMO-ONLY", unexplained: 10, want: 0},
		{name: "no client figure", code: "SAVE10", unexplained: 10, want: 10},
		{name: "matching client figure", code: "SAVE10", unexplained: 10, client: d(10), want: 10},
		{name: "one minor unit of drift", code: "SAVE10", unexplained: 10.01, client: d(10.01), want: 10.01},
		{name: "inflated client figure is capped", code: "SAVE10", unexplained: 20, client: d(20), want: 10.01},
		{name: "coupon plus a manual discount", code: "SAVE10", unexplained: 25, want: 10.01},
		{name: "basis is after line discounts", code: "SAVE10", lineDiscounts: 50, unexplained: 60, client: d(5), want: 5},
		{name: "below minimum order", code: "SAVE10", coupon: map[string]any{"min_order_amount": 150.0}, unexplained: 10, want: 0},
		{name: "expired coupon", code: "SAVE10", coupon: map[string]any{"valid_to": "2020-01-01"}, unexplained: 10, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, repo := couponApplyFixture(t)
			row, _ := repo.Get(ctx, "Coupon", "cp1")
			for k, v := range tc.coupon {
				row[k] = v
			}
			repo.Seed("Coupon", row)
			svc := &DefaultService{}
			p := saleParams{SaleID: "s", TenantID: "t1", CompanyID: "c1", CouponCode: tc.code, CouponDiscount: tc.client}
			got := svc.verifiedSaleCouponDiscount(ctx, crud.NewCRUDPort(repo), p, 100, tc.lineDiscounts, tc.unexplained)
			if math.Abs(got-tc.want) > 1e-6 {
				t.Fatalf("authorized coupon discount = %v, want %v", got, tc.want)
			}
		})
	}
}
