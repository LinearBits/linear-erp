package service

import (
	"context"
	"testing"
	"time"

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
	told   map[string]any
}

func (r *tierRule) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != membershiprule.Key {
		return &runner.Result{}, nil
	}
	r.asked, r.told = r.asked+1, in
	return &runner.Result{
		Output: map[string]any{"qualified_tier": "gold", "discount_pct": 25.0, "grace_days": 14.0},
		Trace:  map[string]any{"source": r.source},
	}, nil
}
func (r *tierRule) Own(context.Context, string) (bool, error)       { return r.source == "company", nil }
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

// A membership that ended still gives its discount in the days of grace of the
// company's own rule; one that runs goes before it.
func TestPricingEngine_DaysOfGraceKeepTheDiscount(t *testing.T) {
	now := time.Now().UTC()
	ended := func(id, tier string, daysAgo int) map[string]any {
		return map[string]any{
			"id": id, "customer_id": "cust-1", "membership_tier_id": tier, "status": "active",
			"expires_at": now.AddDate(0, 0, -daysAgo).Format("2006-01-02"),
		}
	}
	for _, tc := range []struct {
		what    string
		source  string
		members []map[string]any
		price   float64
		told    any
	}{
		{"three days after the end", "company", []map[string]any{ended("m1", "g", 3)}, 75, 3.0},
		{"on the last day of grace", "company", []map[string]any{ended("m1", "g", 14)}, 75, 14.0},
		{"after it", "company", []map[string]any{ended("m1", "g", 15)}, 100, 15.0},
		{"a tier that is no longer used", "company", []map[string]any{ended("m1", "old", 3)}, 100, nil},
		{"renewed on a lower tier since", "company", []map[string]any{ended("m1", "g", 3), ended("m2", "s", -30)}, 95, 0.0},
		{"without a rule of the company", "platform", []map[string]any{ended("m1", "g", 3)}, 100, nil},
	} {
		t.Run(tc.what, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seed := func(entity string, row map[string]any) {
				row["tenant_id"], row["company_id"] = "t1", "c1"
				repo.Seed(entity, row)
			}
			seed("Product", map[string]any{"id": "p1", "price": 100.0})
			seed("Customer", map[string]any{"id": "cust-1"})
			seed("MembershipTier", map[string]any{"id": "g", "tier_code": "GOLD", "discount_percent": 10.0, "status": "active"})
			seed("MembershipTier", map[string]any{"id": "s", "tier_code": "SILVER", "discount_percent": 5.0, "status": "active"})
			seed("MembershipTier", map[string]any{"id": "old", "tier_code": "GOLD", "discount_percent": 10.0, "status": "inactive"})
			for _, member := range tc.members {
				seed("Member", member)
			}
			rule := &tierRule{source: tc.source}
			runner.Register(rule)
			t.Cleanup(func() { runner.Register(nil) })
			ctx := withPricingRequestCache(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))
			for range 2 {
				out, err := testPricingEngine(crud.NewCRUDPort(repo)).ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-1", Quantity: 1, Channel: "pos"})
				if err != nil {
					t.Fatal(err)
				}
				if got := out.FinalPrice.InexactFloat64(); got != tc.price {
					t.Fatalf("costs %v, want %v", got, tc.price)
				}
			}
			if rule.asked > 1 || rule.told["days_expired"] != tc.told {
				t.Fatalf("the rule was asked %d times with days_expired %v, want once with %v", rule.asked, rule.told["days_expired"], tc.told)
			}
		})
	}
}
