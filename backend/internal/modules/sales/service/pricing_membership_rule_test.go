package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type tierRule struct {
	source string
	asked  int
}

func (r *tierRule) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != membershiprule.Key {
		return &runner.Result{}, nil
	}
	r.asked++
	return &runner.Result{Output: map[string]any{"qualified_tier": "gold", "discount_pct": 25.0}, Trace: map[string]any{"source": r.source}}, nil
}
func (*tierRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*tierRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The tier rule a company published sets its tier's discount at the till; the
// example rule nobody edited changes nothing.
func TestPricingEngine_CompanyTierRuleSetsTheDiscount(t *testing.T) {
	for source, want := range map[string]float64{"company": 75, "platform": 90} {
		repo := testutil.NewMockEntityRepository()
		scope := func(row map[string]any) map[string]any {
			row["tenant_id"], row["company_id"] = "t1", "c1"
			return row
		}
		repo.Seed("Product", scope(map[string]any{"id": "p1", "price": 100.0}))
		repo.Seed("Customer", scope(map[string]any{"id": "cust-1", "loyalty_points": 2500.0}))
		repo.Seed("Member", scope(map[string]any{"id": "m1", "customer_id": "cust-1", "membership_tier_id": "g", "status": "active"}))
		repo.Seed("MembershipTier", scope(map[string]any{"id": "g", "tier_code": "GOLD", "discount_percent": 10.0, "status": "active"}))
		rule := &tierRule{source: source}
		runner.Register(rule)
		t.Cleanup(func() { runner.Register(nil) })
		ctx := withPricingRequestCache(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))
		engine := testPricingEngine(crud.NewCRUDPort(repo))
		for range 3 {
			out, err := engine.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-1", Quantity: 1, Channel: "pos"})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.FinalPrice.InexactFloat64(); got != want {
				t.Fatalf("%s rule: price %v, want %v", source, got, want)
			}
		}
		if rule.asked != 1 {
			t.Fatalf("%s rule was asked %d times for one cart", source, rule.asked)
		}
	}
}
