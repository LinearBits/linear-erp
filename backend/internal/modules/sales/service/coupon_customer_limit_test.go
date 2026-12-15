package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A coupon's max_uses_per_customer limits one customer's live redemptions; a
// released (voided) redemption no longer counts, other customers are not
// limited by it, and a limited coupon needs a customer on the sale. Unset or
// 0 is no limit.
func TestRedeemSaleCouponPerCustomerLimit(t *testing.T) {
	cases := []struct {
		name       string
		limit      any
		customer   string
		prior      []map[string]any
		wantStatus int
		wantReason string
	}{
		{name: "no limit by default", customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-1"}, {"customer_id": "cust-1"}}},
		{name: "zero is no limit", limit: 0.0, customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-1"}}},
		{name: "under the limit", limit: 2.0, customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-1"}}},
		{name: "limit reached", limit: 1.0, customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-1"}}, wantStatus: 409, wantReason: "coupon_customer_limit"},
		{name: "released redemption does not count", limit: 1.0, customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-1", "released": true}}},
		{name: "another customer's uses do not count", limit: 1.0, customer: "cust-1", prior: []map[string]any{{"customer_id": "cust-2"}}},
		{name: "limited coupon needs a customer", limit: 1.0, customer: "", wantStatus: 422, wantReason: "coupon_needs_customer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, repo := couponApplyFixture(t)
			row, _ := repo.Get(ctx, "Coupon", "cp1")
			row["max_uses"] = 0.0
			if tc.limit != nil {
				row["max_uses_per_customer"] = tc.limit
			}
			row["current_uses"] = float64(len(tc.prior))
			repo.Seed("Coupon", row)
			for i, prior := range tc.prior {
				red := map[string]any{
					"id": "red-" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1",
					"coupon_id": "cp1", "sale_id": "sale-" + string(rune('a'+i)), "discount_amount": 10.0, "released": false,
				}
				for k, v := range prior {
					red[k] = v
				}
				repo.Seed(couponRedemptionEntity, red)
			}
			err := (&DefaultService{}).redeemSaleCoupon(ctx, crud.NewCRUDPort(repo), saleParams{
				SaleID: "sale-new", TenantID: "t1", CompanyID: "c1", CustomerID: tc.customer,
				CouponCode: "SAVE10", CouponApplied: 10,
			})
			if got := apperr.HTTPStatus(err); tc.wantStatus != 0 && got != tc.wantStatus {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.wantStatus)
			}
			if tc.wantStatus == 0 && err != nil {
				t.Fatal(err)
			}
			if tc.wantReason != "" && appErrReason(err) != tc.wantReason {
				t.Fatalf("reason of %v, want %s", err, tc.wantReason)
			}
			stored, _ := repo.Get(ctx, "Coupon", "cp1")
			wantUses := float64(len(tc.prior))
			if tc.wantStatus == 0 {
				wantUses++
			}
			if got := conv.ToFloat64(stored["current_uses"]); got != wantUses {
				t.Fatalf("current_uses = %v, want %v", got, wantUses)
			}
		})
	}
}

// max_uses_per_customer is saved as a whole number of 0 or more.
func TestNormalizeCouponPerCustomerLimit(t *testing.T) {
	data := map[string]any{"code": "x", "discount_type": "percentage", "discount_value": 10.0, "max_uses_per_customer": 3.0}
	if err := NormalizeCouponCreate(t.Context(), data); err != nil || data["max_uses_per_customer"] != int64(3) {
		t.Fatalf("normalized = %v (%v)", data["max_uses_per_customer"], err)
	}
	for _, bad := range []any{-1.0, 1.5, "many"} {
		data := map[string]any{"code": "x", "discount_type": "percentage", "discount_value": 10.0, "max_uses_per_customer": bad}
		if err := NormalizeCouponCreate(t.Context(), data); apperr.HTTPStatus(err) != 422 {
			t.Fatalf("max_uses_per_customer %v: err = %v, want 422", bad, err)
		}
	}
}
