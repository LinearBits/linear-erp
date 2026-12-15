package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPricingEngine_ResolvePrice_appliesCustomerGroupDiscount(t *testing.T) {
	cases := []struct {
		name       string
		group      map[string]any
		wantPrice  float64
		wantSource string
	}{
		{"active group", map[string]any{"discount_percentage": 15.0, "status": "active", "is_active": true}, 85, "customer_group"},
		{"inactive group", map[string]any{"discount_percentage": 15.0, "status": "inactive", "is_active": false}, 100, "product"},
		{"no discount", map[string]any{"discount_percentage": 0.0, "status": "active"}, 100, "product"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
			group := map[string]any{"id": "g1", "tenant_id": "t1", "company_id": "c1"}
			for k, v := range tc.group {
				group[k] = v
			}
			repo.Seed("CustomerGroup", group)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{
				ProductID: "p1", CustomerID: "cust-1", CustomerGroupID: "g1", Quantity: 1, Channel: "sales",
			})
			if err != nil {
				t.Fatal(err)
			}
			if out.FinalPrice.InexactFloat64() != tc.wantPrice {
				t.Fatalf("final=%v source=%q, want %v", out.FinalPrice, out.PriceSource, tc.wantPrice)
			}
			if tc.wantSource == "customer_group" && out.PriceSource != "customer_group" {
				t.Fatalf("source=%q, want customer_group", out.PriceSource)
			}
		})
	}
}

// A discounted unit price is rounded to the company currency's minor units:
// three decimals for KWD, none for JPY, two for EGP. It used to be two
// decimals for every currency.
func TestPricingEngine_ResolvePrice_roundsADiscountToTheCompanyCurrency(t *testing.T) {
	for _, tc := range []struct {
		currency string
		price    float64
		want     float64
	}{
		{"EGP", 85, 74.38},    // 74.375
		{"KWD", 1.115, 0.976}, // 0.975625
		{"JPY", 85, 74},       // 74.375
	} {
		t.Run(tc.currency, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": tc.currency})
			repo.Seed("Product", map[string]any{"id": "p1", "price": tc.price, "tenant_id": "t1", "company_id": "c1"})
			repo.Seed("CustomerGroup", map[string]any{"id": "g1", "tenant_id": "t1", "company_id": "c1", "discount_percentage": 12.5, "status": "active"})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{
				ProductID: "p1", CustomerID: "cust-1", CustomerGroupID: "g1", Quantity: 1, Channel: "sales",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.FinalPrice.InexactFloat64(); got != tc.want {
				t.Fatalf("%s price = %v, want %v", tc.currency, got, tc.want)
			}
		})
	}
}

// A customer discount does not quote a price under the product's own minimum:
// the till and an order confirmation would then ask for an approval on every
// such sale. A product already priced under its minimum is left alone.
func TestPricingEngine_ResolvePrice_keepsADiscountAboveTheMinimumPrice(t *testing.T) {
	for _, tc := range []struct {
		name       string
		minPrice   float64
		wantPrice  float64
		wantSource string
	}{
		{"discount would go under the minimum", 90, 90, "min_price"},
		{"discount stays above the minimum", 60, 75, "customer_group"},
		{"no minimum", 0, 75, "customer_group"},
		{"catalog price already under the minimum", 120, 75, "customer_group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "min_price": tc.minPrice, "tenant_id": "t1", "company_id": "c1"})
			repo.Seed("CustomerGroup", map[string]any{"id": "g1", "tenant_id": "t1", "company_id": "c1", "discount_percentage": 25.0, "status": "active"})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{
				ProductID: "p1", CustomerID: "cust-1", CustomerGroupID: "g1", Quantity: 2, Channel: "sales",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.FinalPrice.InexactFloat64(); got != tc.wantPrice || out.PriceSource != tc.wantSource {
				t.Fatalf("price = %v (%s), want %v (%s)", got, out.PriceSource, tc.wantPrice, tc.wantSource)
			}
			if got := out.LineTotal.InexactFloat64(); got != tc.wantPrice*2 {
				t.Fatalf("line total = %v, want %v", got, tc.wantPrice*2)
			}
		})
	}
}
