package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Archiving retires a B2B tier, a membership tier or a customer group but
// leaves its status active: its discount must stop with it.
func TestPricingEngine_ArchivedTiersAndGroupsGiveNoDiscount(t *testing.T) {
	for _, archived := range []bool{false, true} {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
		repo.Seed("B2bContract", map[string]any{"id": "k1", "customer_id": "cust-b2b", "tier_id": "b2b-gold", "status": "active", "tenant_id": "t1", "company_id": "c1"})
		repo.Seed("B2bTier", map[string]any{"id": "b2b-gold", "discount_percent": 20.0, "status": "active", "archived": archived, "tenant_id": "t1", "company_id": "c1"})
		repo.Seed("Member", map[string]any{"id": "m1", "customer_id": "cust-member", "membership_tier_id": "tier-gold", "status": "active", "tenant_id": "t1", "company_id": "c1"})
		repo.Seed("MembershipTier", map[string]any{"id": "tier-gold", "discount_percent": 10.0, "status": "active", "archived": archived, "tenant_id": "t1", "company_id": "c1"})
		repo.Seed("CustomerGroup", map[string]any{"id": "g1", "discount_percentage": 15.0, "status": "active", "is_active": true, "archived": archived, "tenant_id": "t1", "company_id": "c1"})
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
		eng := testPricingEngine(crud.NewCRUDPort(repo))
		for _, tc := range []struct {
			req  types.ResolvePriceRequest
			want float64
		}{
			{types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-b2b", Quantity: 1, Channel: "pos"}, 80},
			{types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-member", Quantity: 1, Channel: "pos"}, 90},
			{types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-1", CustomerGroupID: "g1", Quantity: 1, Channel: "sales"}, 85},
		} {
			want := tc.want
			if archived {
				want = 100
			}
			out, err := eng.ResolvePrice(ctx, tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if got := out.FinalPrice.InexactFloat64(); got != want {
				t.Fatalf("archived=%v customer %s: price %v (%s), want %v", archived, tc.req.CustomerID, got, out.PriceSource, want)
			}
		}
	}
}
