package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPricingEngine_ResolvePrice_appliesMembershipTierDiscount(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Member", map[string]any{
		"id": "m1", "customer_id": "cust-1", "membership_tier_id": "tier-gold",
		"status": "active", "tenant_id": "t1", "company_id": "c1",
	})
	repo.Seed("MembershipTier", map[string]any{
		"id": "tier-gold", "discount_percent": 10.0, "status": "active",
		"tenant_id": "t1", "company_id": "c1",
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{
		ProductID: "p1", CustomerID: "cust-1", Quantity: 1, Channel: "pos",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 90.0 || out.PriceSource != "membership_tier" {
		t.Fatalf("expected membership 90, got final=%v source=%q", out.FinalPrice, out.PriceSource)
	}
}

// Nothing moves a member out of active when expires_at passes: pricing stops
// the tier discount itself, the day after the expiry date.
func TestPricingEngine_ResolvePrice_expiredMembershipEarnsNoTierDiscount(t *testing.T) {
	today := time.Now().UTC()
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	cases := []struct {
		name      string
		members   []map[string]any
		wantPrice float64
	}{
		{name: "expired yesterday", members: []map[string]any{{"id": "m1", "expires_at": day(-1)}}, wantPrice: 100},
		{name: "expired at an instant", members: []map[string]any{{"id": "m1", "expires_at": today.Add(-time.Minute).Format(time.RFC3339Nano)}}, wantPrice: 100},
		{name: "expires today", members: []map[string]any{{"id": "m1", "expires_at": day(0)}}, wantPrice: 90},
		{name: "no expiry", members: []map[string]any{{"id": "m1"}}, wantPrice: 90},
		{name: "unreadable expiry", members: []map[string]any{{"id": "m1", "expires_at": "soon"}}, wantPrice: 100},
		{name: "renewed after a lapsed one", members: []map[string]any{{"id": "m1", "expires_at": day(-30)}, {"id": "m2", "expires_at": day(30)}}, wantPrice: 90},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
			repo.Seed("MembershipTier", map[string]any{
				"id": "tier-gold", "discount_percent": 10.0, "status": "active", "tenant_id": "t1", "company_id": "c1",
			})
			for _, member := range tc.members {
				member["customer_id"], member["membership_tier_id"], member["status"] = "cust-1", "tier-gold", "active"
				member["tenant_id"], member["company_id"] = "t1", "c1"
				repo.Seed("Member", member)
			}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{
				ProductID: "p1", CustomerID: "cust-1", Quantity: 1, Channel: "pos",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.FinalPrice.InexactFloat64(); got != tc.wantPrice {
				t.Fatalf("price = %v (source %q), want %v", got, out.PriceSource, tc.wantPrice)
			}
		})
	}
}

func TestPricingEngine_ResolvePrice_usesVariantBase(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("ProductVariant", map[string]any{
		"id": "v1", "product_id": "p1", "price": 125.0, "pricing_mode": "fixed", "tenant_id": "t1", "company_id": "c1",
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	eng := testPricingEngine(crud.NewCRUDPort(repo))

	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", VariantID: "v1", Quantity: 1, Channel: "pos"})
	if err != nil {
		t.Fatal(err)
	}
	if out.BasePrice.InexactFloat64() != 125.0 || out.PriceSource != "variant" {
		t.Fatalf("expected variant base 125, got base=%v source=%q", out.BasePrice, out.PriceSource)
	}
}

func TestPricingEngine_ResolvePrice_usesBasePrice(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 25.0, "selling_price": 0.0})

	eng := testPricingEngine(crud.NewCRUDPort(repo))
	out, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
		ProductID: "p1",
		Quantity:  2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.FinalPrice.InexactFloat64() != 25.0 {
		t.Fatalf("final_price got %v", out.FinalPrice)
	}
	if out.LineTotal.InexactFloat64() != 50.0 {
		t.Fatalf("line_total got %v", out.LineTotal)
	}
	if out.PriceSource != "base_price" {
		t.Fatalf("price_source got %v", out.PriceSource)
	}
}

func TestPricingEngine_ResolvePrice_requiresProductID(t *testing.T) {
	ctx := testutil.AdminContext(t)
	eng := testPricingEngine(crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	_, err := eng.ResolvePrice(ctx, types.ResolvePriceRequest{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
