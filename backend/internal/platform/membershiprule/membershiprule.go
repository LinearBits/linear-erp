// Package membershiprule reads a company's own membership tier rule
// (memberships.tier_policy): the tier a customer's points and spending reach,
// the discount it gives, and whether and how a lapsed membership renews. The
// till's prices and the memberships app ask the same question here.
package membershiprule

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// Key is the rule's logic key.
const Key = "memberships.tier_policy"

// Input is what the rule decides from.
type Input struct {
	PointsBalance float64
	LifetimeSpend float64
	// Tier is the tier held now, by its code or name.
	Tier string
	// DaysExpired is how long ago the membership ended; 0 while it runs.
	DaysExpired int
}

// Result is what the company's own rule says. Own is false when nobody here
// published one: then the tier itself decides everything.
type Result struct {
	Own             bool
	QualifiedTier   string
	DiscountPercent float64
	HasDiscount     bool
	RenewalAllowed  bool
	GraceDays       int
}

// Evaluate runs the rule. The platform's default is an example with tiers and
// percentages nobody here chose, so it decides nothing.
func Evaluate(ctx context.Context, in Input) Result {
	none := Result{RenewalAllowed: true}
	r, ok := logicinvoke.ResolveOptional(ctx, Key, map[string]any{
		"points_balance": max(in.PointsBalance, 0),
		"lifetime_spend": max(in.LifetimeSpend, 0),
		"current_tier":   strings.ToLower(strings.TrimSpace(in.Tier)),
		"days_expired":   float64(max(in.DaysExpired, 0)),
	})
	if !ok || r.Error != "" || !r.UsedLogic || !r.Source.Own() {
		return none
	}
	out := Result{Own: true, RenewalAllowed: true}
	if tier, found := logicinvoke.StringOutput(r.Output, "qualified_tier"); found {
		out.QualifiedTier = strings.TrimSpace(tier)
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "discount_pct"); found && pct >= 0 && pct <= 100 {
		out.DiscountPercent, out.HasDiscount = pct, true
	}
	if allow, found := logicinvoke.BoolOutput(r.Output, "renewal_allowed"); found {
		out.RenewalAllowed = allow
	}
	if grace, found := logicinvoke.FloatOutput(r.Output, "grace_days"); found && grace >= 0 {
		out.GraceDays = int(grace)
	}
	return out
}

// InputFor is the rule's input for a customer who holds tier.
func InputFor(customer, tier map[string]any, daysExpired int) Input {
	return Input{
		PointsBalance: conv.ToFloat64(customer["loyalty_points"]),
		LifetimeSpend: conv.ToFloat64(customer["total_purchases"]),
		Tier:          TierName(tier),
		DaysExpired:   daysExpired,
	}
}

// TierName is how the rule names a tier: its code, else its name.
func TierName(tier map[string]any) string {
	if code := strings.TrimSpace(conv.AsString(tier["tier_code"])); code != "" {
		return strings.ToLower(code)
	}
	return strings.ToLower(strings.TrimSpace(conv.AsString(tier["name"])))
}

// Names reports whether name, as the rule wrote it, is tier.
func Names(tier map[string]any, name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (strings.EqualFold(name, strings.TrimSpace(conv.AsString(tier["tier_code"]))) ||
		strings.EqualFold(name, strings.TrimSpace(conv.AsString(tier["name"]))))
}

// Discount is the percentage tier gives a customer: the tier's own, unless the
// company's rule says that is the tier they qualify for, and then the rule's.
func (r Result) Discount(tier map[string]any) float64 {
	if r.Own && r.HasDiscount && (r.QualifiedTier == "" || Names(tier, r.QualifiedTier)) {
		return r.DiscountPercent
	}
	return conv.ToFloat64(tier["discount_percent"])
}
