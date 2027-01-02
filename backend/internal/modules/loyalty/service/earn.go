package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Points earning has one rule, here: a sale's earnable amount (pre-tax,
// post-discount, paid with earning tenders) times the company's active
// program rate (points_per_unit) times the customer's tier multiplier. The
// company's published loyalty.calculate rule sets the multiplier, or fixes the
// number of points, and the customer's tier; without one the tier's default
// multiplier applies. The till's preview (calculateLoyaltyPoints) and the
// award on sale.created both quote it.

const (
	loyaltyCalculateLogicKey = "loyalty.calculate"
	defaultLoyaltyTier       = "bronze"
	defaultLoyaltyChannel    = "pos"
)

// TierMultiplier is a tier's default earn multiplier.
func TierMultiplier(tier string) float64 {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "platinum":
		return 3.0
	case "gold":
		return 2.0
	case "silver":
		return 1.5
	default:
		return 1.0
	}
}

// A customer without an account can earn points on their first purchase.
func (d *DomainService) customerEarnState(ctx context.Context, tenantID, companyID, customerID string) (tier string, balance float64, eligible bool, err error) {
	if strings.TrimSpace(customerID) == "" || d.deps.DB == nil {
		return "", 0, false, nil
	}
	const query = `
		SELECT COALESCE(tier, ''), COALESCE(total_points, 0),
		       LOWER(TRIM(COALESCE(status, 'active'))) = 'active'
		FROM loyalty_accounts
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		  AND voided = FALSE AND archived = FALSE
		LIMIT 1
	`
	if err := d.deps.DB.QueryRow(ctx, query, tenantID, companyID, strings.TrimSpace(customerID)).Scan(&tier, &balance, &eligible); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, true, nil
		}
		return "", 0, false, err
	}
	return tier, balance, eligible, nil
}

// QuoteEarn is what earnable earns the customer in the company. A company
// without an active program earns nothing.
func (d *DomainService) QuoteEarn(ctx context.Context, tenantID, companyID, customerID string, earnable float64, channel string) (plugincaps.LoyaltyEarnQuote, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.QuoteEarn")
	defer span.End()
	rate, err := d.ActivePointsPerUnit(ctx, tenantID, companyID)
	if err != nil {
		return plugincaps.LoyaltyEarnQuote{}, err
	}
	tier, balance, eligible, err := d.customerEarnState(ctx, tenantID, companyID, customerID)
	if err != nil {
		return plugincaps.LoyaltyEarnQuote{}, err
	}
	if !eligible {
		rate = 0
	}
	return quoteEarn(ctx, customerID, rate, tier, balance, earnable, channel), nil
}

// quoteEarn applies the earn rule to the company's rate and the customer's
// tier and balance.
func quoteEarn(ctx context.Context, customerID string, rate float64, tier string, balance, earnable float64, channel string) plugincaps.LoyaltyEarnQuote {
	if tier == "" {
		tier = defaultLoyaltyTier
	}
	quote := plugincaps.LoyaltyEarnQuote{Rate: rate, Tier: tier, Multiplier: TierMultiplier(tier), Balance: balance}
	if earnable <= 0 || rate <= 0 {
		return quote
	}
	if strings.TrimSpace(channel) == "" {
		channel = defaultLoyaltyChannel
	}
	// Tiers are saved as typed ("Gold"); the rule tables match lower case.
	r := logicinvoke.Resolve(ctx, loyaltyCalculateLogicKey, map[string]any{
		"customer_id":   customerID,
		"amount":        earnable,
		"customer_tier": ruleTier(tier),
		"channel":       channel,
		"points_rate":   rate,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if r.UsedLogic && r.Error == "" {
		if v, found := logicinvoke.FloatOutput(r.Output, "multiplier"); found && v >= 0 {
			quote.Multiplier = v
		}
		if t := strings.TrimSpace(conv.AsString(r.Output["tier"])); t != "" {
			quote.Tier = t
		}
		if r.Source.Own() {
			quote.MovesTo = ruledTier(ctx, tier, quote.Tier)
		}
	}
	quote.Points = roundPoints(earnable * rate * quote.Multiplier)
	if fixed, _ := logicinvoke.BoolOutput(r.Output, "points_fixed"); fixed && r.Error == "" {
		if pts, ok := conv.AsFloat64(r.Output["points_earned"]); ok && !math.IsNaN(pts) && !math.IsInf(pts, 0) {
			quote.Points = roundPoints(max(0, pts))
		}
	}
	return quote
}

// ResolveLoyaltyContext enriches a loyalty.calculate rule's input with the
// company's program rate and the customer's tier (the rule's
// loyalty-resolve-context step).
func (d *DomainService) ResolveLoyaltyContext(ctx context.Context, input map[string]any) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DomainService.ResolveLoyaltyContext")
	defer span.End()
	out := make(map[string]any, len(input)+4)
	for k, v := range input {
		out[k] = v
	}
	if strings.TrimSpace(conv.AsString(out["channel"])) == "" {
		out["channel"] = defaultLoyaltyChannel
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return out, err
	}
	rate, err := d.ActivePointsPerUnit(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return out, err
	}
	accountTier, _, eligible, err := d.customerEarnState(ctx, resolved.TenantID, resolved.CompanyID, conv.AsString(out["customer_id"]))
	if err != nil {
		return out, err
	}
	if !eligible && strings.TrimSpace(conv.AsString(out["customer_id"])) != "" {
		rate = 0
	}
	out["points_rate"] = rate
	tier := strings.TrimSpace(conv.AsString(out["customer_tier"]))
	if tier == "" {
		tier = accountTier
	}
	if tier == "" {
		tier = defaultLoyaltyTier
	}
	out["customer_tier"] = ruleTier(tier)
	return out, nil
}

// ruleTier is a tier as the loyalty.calculate rule tables spell it.
func ruleTier(tier string) string {
	return strings.ToLower(strings.TrimSpace(tier))
}
