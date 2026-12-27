package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestApplyPromotions_RoundsToCompanyCurrencyDecimals(t *testing.T) {
	cases := []struct {
		currency      string
		unitPrice     float64
		wantDiscount  float64
		wantCartTotal float64
		wantFinal     float64
	}{
		{"JPY", 1003, 100, 1003, 903},
		{"KWD", 1.234, 0.123, 1.234, 1.111},
	}
	for _, tc := range cases {
		t.Run(tc.currency, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.ListFilterFunc = tenantStatusFilter
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": tc.currency, "status": "active"})
			repo.Seed("Promotion", map[string]any{
				"id": "promo-pct", "tenant_id": "t1", "company_id": "c1", "status": "active",
				"applies_to": "all", "promotion_type": "percentage", "discount_value": 10.0,
			})
			repo.Seed("Product", map[string]any{
				"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "P1", "price": tc.unitPrice,
			})
			e := newTestPromotionEngine(repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			if got, err := promotionDecimals(ctx, e.repo, "c1"); err != nil || got != money.Decimals(tc.currency) {
				t.Fatalf("promotionDecimals = %d, %v, want %d", got, err, money.Decimals(tc.currency))
			}
			out, err := e.ApplyPromotions(ctx, types.ApplyPromotionsRequest{
				TenantID: "t1", CompanyID: "c1",
				Items: []types.LineItemDTO{{ProductID: "p1", Quantity: 1, UnitPrice: decimal.NewFromFloat(tc.unitPrice)}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !out.TotalDiscount.Equal(decimal.NewFromFloat(tc.wantDiscount)) {
				t.Fatalf("discount = %s, want %v", out.TotalDiscount, tc.wantDiscount)
			}
			if !out.CartTotal.Equal(decimal.NewFromFloat(tc.wantCartTotal)) {
				t.Fatalf("cart = %s, want %v", out.CartTotal, tc.wantCartTotal)
			}
			if !out.FinalTotal.Equal(decimal.NewFromFloat(tc.wantFinal)) {
				t.Fatalf("final = %s, want %v", out.FinalTotal, tc.wantFinal)
			}
		})
	}
}
