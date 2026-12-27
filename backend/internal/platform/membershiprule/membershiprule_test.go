package membershiprule

import (
	"context"
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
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

// ownRule is a rule the company wrote, or while example is set the platform's.
type ownRule struct {
	*stub
	example bool
}

func (r ownRule) Own(context.Context, string) (bool, error) { return !r.example, nil }

func register(t *testing.T, rule ownRule, spent SpendingReader) {
	t.Helper()
	rule.source = "company"
	if rule.example {
		rule.source = "platform"
	}
	runner.Register(rule)
	RegisterSpending(spent)
	t.Cleanup(func() { runner.Register(nil); RegisterSpending(nil) })
}

func TestEvaluate_TellsTheRuleWhatIsTrueOfTheCustomer(t *testing.T) {
	ctx := context.Background()
	customer := map[string]any{"id": "c1", "loyalty_points": 40.0, "total_points_earned": 2400.0, "total_purchases": 0.0}
	asked := ""
	spent := func(_ context.Context, id string) (float64, error) { asked = id; return 5200, nil }

	rule := ownRule{stub: &stub{out: map[string]any{"qualified_tier": "gold"}}}
	register(t, rule, spent)
	if got := Evaluate(ctx, InputFor(customer, gold, 0)); !got.Own || !got.RenewalAllowed || got.HasDiscount {
		t.Fatalf("a rule that says nothing of the renewal and the discount: %+v", got)
	}
	if asked != "c1" || rule.in["lifetime_spend"] != 5200.0 || rule.in["points_earned"] != 2400.0 || rule.in["points_balance"] != 40.0 ||
		rule.in["current_tier"] != "gold" || rule.in["current_tier_name"] != "Gold club" {
		t.Fatalf("the rule was asked with %v about %q", rule.in, asked)
	}
	customer["total_purchases"] = 9000.0
	if Evaluate(ctx, InputFor(customer, gold, 0)); rule.in["lifetime_spend"] != 9000.0 {
		t.Fatalf("spending kept on the customer was lost: %v", rule.in["lifetime_spend"])
	}

	asked = ""
	register(t, ownRule{stub: &stub{}, example: true}, spent)
	if Evaluate(ctx, InputFor(customer, gold, 0)); asked != "" {
		t.Fatal("spending was added up for a rule that decides nothing")
	}

	rule = ownRule{stub: &stub{out: map[string]any{"qualified_tier": "standard"}}}
	register(t, rule, func(context.Context, string) (float64, error) { return 0, errors.New("the database is away") })
	if got := Evaluate(ctx, InputFor(customer, gold, 0)); got != (Result{RenewalAllowed: true}) || rule.in != nil {
		t.Fatalf("a rule was asked without knowing the spending: %+v, %v", got, rule.in)
	}
}

// records are the rows InGrace reads; every read is counted.
type records struct {
	rows map[string]map[string]any
	read int
}

func (r *records) Get(_ context.Context, entity, id string) (map[string]any, error) {
	r.read++
	if row := r.rows[entity+" "+id]; row != nil {
		return row, nil
	}
	return nil, apperr.NotFound(entity, id)
}

func TestInGrace(t *testing.T) {
	ctx := context.Background()
	member := map[string]any{"customer_id": "c1", "membership_tier_id": "t1"}
	found := &records{rows: map[string]map[string]any{"Customer c1": {"id": "c1"}, "MembershipTier t1": gold}}
	rule := ownRule{stub: &stub{out: map[string]any{"grace_days": 14.0}}}
	register(t, rule, nil)
	for days, want := range map[int]bool{0: false, 1: true, 14: true, 15: false} {
		if got, err := InGrace(ctx, found, member, days); err != nil || got != want {
			t.Errorf("%d days after the end: in grace %v (%v), want %v", days, got, err, want)
		}
	}
	if rule.in["days_expired"] == nil || rule.in["current_tier_name"] != "Gold club" {
		t.Errorf("the rule was asked with %v", rule.in)
	}
	if got, err := InGrace(ctx, &records{}, member, 3); err != nil || !got {
		t.Errorf("a member whose tier and customer are gone: %v (%v)", got, err)
	}

	found.read = 0
	register(t, ownRule{stub: &stub{out: map[string]any{"grace_days": 14.0}}, example: true}, nil)
	if got, err := InGrace(ctx, found, member, 3); err != nil || got || found.read != 0 {
		t.Errorf("the platform's example gave grace: %v (%v) after %d reads", got, err, found.read)
	}
}
