package membershiprule

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stub struct {
	source string
	out    map[string]any
	in     map[string]any
}

func (s *stub) Execute(_ context.Context, _ string, in map[string]any, _ string) (*runner.Result, error) {
	s.in = in
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": s.source}}, nil
}
func (*stub) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stub) IsPublished(context.Context, string) (bool, error) { return true, nil }

var gold = map[string]any{"tier_code": "GOLD", "name": "Gold club", "discount_percent": 12.0}

func evaluate(t *testing.T, source string, out map[string]any) (Result, *stub) {
	t.Helper()
	s := &stub{source: source, out: out}
	runner.Register(s)
	t.Cleanup(func() { runner.Register(nil) })
	customer := map[string]any{"loyalty_points": 2400.0, "total_purchases": 3000.0}
	return Evaluate(context.Background(), InputFor(customer, gold, 3)), s
}

func TestEvaluate_OwnRule(t *testing.T) {
	got, s := evaluate(t, "company", map[string]any{
		"qualified_tier": "gold", "discount_pct": 10.0, "renewal_allowed": false, "grace_days": 30.0,
	})
	if want := (Result{Own: true, QualifiedTier: "gold", DiscountPercent: 10, HasDiscount: true, GraceDays: 30}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if s.in["points_balance"] != 2400.0 || s.in["lifetime_spend"] != 3000.0 || s.in["current_tier"] != "gold" || s.in["days_expired"] != 3.0 {
		t.Fatalf("the rule was asked with %v", s.in)
	}
	if pct := got.Discount(gold); pct != 10 {
		t.Errorf("the rule names this tier and gives 10%%, got %v", pct)
	}
	if pct := got.Discount(map[string]any{"tier_code": "SILVER", "discount_percent": 5.0}); pct != 5 {
		t.Errorf("a tier the rule does not name keeps its own discount, got %v", pct)
	}
}

func TestEvaluate_TheExampleRuleDecidesNothing(t *testing.T) {
	got, _ := evaluate(t, "platform", map[string]any{
		"qualified_tier": "gold", "discount_pct": 10.0, "renewal_allowed": false, "grace_days": 30.0,
	})
	if got != (Result{RenewalAllowed: true}) {
		t.Fatalf("got %+v", got)
	}
	if pct := got.Discount(gold); pct != 12 {
		t.Errorf("the tier's own discount is 12%%, got %v", pct)
	}
}
