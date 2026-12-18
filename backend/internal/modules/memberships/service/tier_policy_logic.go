package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const membershipsTierPolicyLogicKey = "memberships.tier_policy"

// MembershipTierPolicyResult holds outputs from memberships.tier_policy.
type MembershipTierPolicyResult struct {
	QualifiedTier  string
	DiscountPct    float64
	RenewalAllowed bool
	GraceDays      int
	UsedLogic      bool
}

// EvaluateMembershipTierPolicy evaluates membership tier qualification,
// discount percent, renewal eligibility, and grace days via decision table.
func EvaluateMembershipTierPolicy(
	ctx context.Context,
	pointsBalance, lifetimeSpend float64,
	currentTier string,
	daysExpired int,
) MembershipTierPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, membershipsTierPolicyLogicKey, map[string]any{
		"points_balance": max(pointsBalance, 0),
		"lifetime_spend": max(lifetimeSpend, 0),
		"current_tier":   strings.ToLower(strings.TrimSpace(currentTier)),
		"days_expired":   float64(max(daysExpired, 0)),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return MembershipTierPolicyResult{RenewalAllowed: true}
	}
	out := MembershipTierPolicyResult{RenewalAllowed: true, UsedLogic: true}
	if tier, found := logicinvoke.StringOutput(r.Output, "qualified_tier"); found {
		out.QualifiedTier = tier
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "discount_pct"); found && pct >= 0 && pct <= 100 {
		out.DiscountPct = pct
	}
	if allow, found := logicinvoke.BoolOutput(r.Output, "renewal_allowed"); found {
		out.RenewalAllowed = allow
	}
	if grace, found := logicinvoke.FloatOutput(r.Output, "grace_days"); found && grace >= 0 {
		out.GraceDays = int(grace)
	}
	return out
}
