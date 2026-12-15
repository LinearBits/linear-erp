package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// programOn is a company whose loyalty programme switch (pos_loyalty_program,
// off by default in the shop) is on, so loyalty.calculate may run.
type programOn struct{}

func (programOn) IsEnabled(context.Context, string) bool { return true }

func TestTierMultiplier(t *testing.T) {
	for tier, want := range map[string]float64{"platinum": 3, "Gold": 2, "silver": 1.5, "bronze": 1, "basic": 1, "": 1} {
		if got := TierMultiplier(tier); got != want {
			t.Fatalf("TierMultiplier(%q) = %v, want %v", tier, got, want)
		}
	}
}

func TestQuoteEarnWithoutRule(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	cases := []struct {
		name               string
		rate, earnable     float64
		tier               string
		points, multiplier float64
	}{
		{"no program earns nothing", 0, 100, "gold", 0, 2},
		{"nothing earnable earns nothing", 2, 0, "", 0, 1},
		{"rate times amount", 2, 25, "", 50, 1},
		{"gold doubles", 0.5, 10.01, "gold", 10.01, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := quoteEarn(ctx, "cust-1", tc.rate, tc.tier, 7, tc.earnable, "")
			if q.Points != tc.points || q.Multiplier != tc.multiplier || q.Balance != 7 || q.Rate != tc.rate {
				t.Fatalf("quote = %+v", q)
			}
		})
	}
}

type multiplierRule struct {
	output map[string]any
	seen   *map[string]any
}

func (r multiplierRule) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	if r.seen != nil {
		*r.seen = input
	}
	return &runner.Result{Output: r.output}, nil
}
func (multiplierRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (multiplierRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

// A published loyalty.calculate rule sets the multiplier and tier; the rate
// still applies (the rule's own points_earned leaves the rate out).
func TestQuoteEarnUsesTheRuleMultiplier(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(multiplierRule{output: map[string]any{"multiplier": 2.2, "tier": "gold", "points_earned": 220.0}})
	features.RegisterCompanyFlags(programOn{})
	t.Cleanup(func() { runner.Register(nil); features.RegisterCompanyFlags(nil) })
	q := quoteEarn(ctx, "cust-1", 0.5, "silver", 0, 100, "pos")
	if q.Multiplier != 2.2 || q.Tier != "gold" || q.Points != 110 {
		t.Fatalf("quote = %+v", q)
	}
}

// Tiers are saved as typed ("Gold"); the rule tables match lower case.
func TestQuoteEarnHandsTheRuleALowerCaseTier(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	var seen map[string]any
	runner.Register(multiplierRule{output: map[string]any{"multiplier": 2.0, "tier": "gold"}, seen: &seen})
	features.RegisterCompanyFlags(programOn{})
	t.Cleanup(func() { runner.Register(nil); features.RegisterCompanyFlags(nil) })
	quoteEarn(ctx, "cust-1", 1, " Gold ", 0, 100, "pos")
	if seen["customer_tier"] != "gold" {
		t.Fatalf("rule saw tier %q, want gold", seen["customer_tier"])
	}
}
