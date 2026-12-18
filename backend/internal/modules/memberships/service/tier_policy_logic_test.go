package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubMembershipTierRunner struct{ out map[string]any }

func (s *stubMembershipTierRunner) Execute(context.Context, string, map[string]any, string) (*runner.Result, error) {
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company"}}, nil
}
func (*stubMembershipTierRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubMembershipTierRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

func TestEvaluateMembershipTierPolicy(t *testing.T) {
	runner.Register(&stubMembershipTierRunner{out: map[string]any{
		"qualified_tier":  "gold",
		"discount_pct":    10.0,
		"renewal_allowed": true,
		"grace_days":      30.0,
	}})
	t.Cleanup(func() { runner.Register(nil) })
	got := EvaluateMembershipTierPolicy(context.Background(), 2400, 3000, "silver", 0)
	if !got.UsedLogic || got.QualifiedTier != "gold" || got.DiscountPct != 10 || !got.RenewalAllowed || got.GraceDays != 30 {
		t.Fatalf("unexpected membership tier result: %+v", got)
	}
}
