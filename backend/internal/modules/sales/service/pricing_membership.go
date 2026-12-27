package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/membershiprule"
)

// applyMembershipTierDiscount applies the discount of the customer's membership
// (membershipDiscountPct). Skipped when B2B already adjusted the price.
func (e *PricingEngine) applyMembershipTierDiscount(
	ctx context.Context,
	tenantID, companyID, customerID string,
	basePrice float64,
	now time.Time,
) (float64, bool, error) {
	if basePrice <= 0 {
		return basePrice, false, nil
	}
	pct, err := e.membershipDiscountPct(ctx, tenantID, companyID, customerID, now)
	if err != nil {
		return basePrice, false, err
	}
	price, used := percentDiscountedPrice(basePrice, pct)
	return price, used, nil
}

// membershipDiscountPct is the tier's discount for an active Member linked to
// the customer: MembershipTier.discount_percent, or what the company's own
// membership tier rule gives that tier. A membership that ended counts in the
// days of grace of that rule, when the customer has none that runs. 0 without
// one.
func (e *PricingEngine) membershipDiscountPct(ctx context.Context, tenantID, companyID, customerID string, now time.Time) (float64, error) {
	if e.repo == nil {
		return 0, nil
	}
	percent := 0.0
	found := func(ended bool) (bool, error) {
		var findErr error
		row, err := e.firstActiveCustomerRow(ctx, "Member", tenantID, companyID, customerID, func(member map[string]any) bool {
			days, known := e.membershipEnded(ctx, companyID, member, now)
			if !known || ended != (days > 0) {
				return false
			}
			var covered bool
			percent, covered, findErr = e.membershipBenefit(ctx, customerID, member, days)
			if findErr != nil {
				return true
			}
			return covered
		})
		if err != nil {
			return false, err
		}
		if findErr != nil {
			return false, findErr
		}
		return row != nil, nil
	}
	ok, err := found(false)
	if err != nil {
		return 0, err
	}
	if ok {
		return percent, nil
	}
	if membershiprule.Own(ctx) {
		ok, err = found(true)
		if err != nil {
			return 0, err
		}
		if ok {
			return percent, nil
		}
	}
	return 0, nil
}

// membershipBenefit is the discount of a member whose membership ended days ago
// (0: it runs), and whether it still counts. One that runs counts without a
// tier in use too: it gives nothing then.
func (e *PricingEngine) membershipBenefit(ctx context.Context, customerID string, member map[string]any, days int) (percent float64, counts bool, err error) {
	tierID := membershipTierID(member)
	if tierID == "" {
		return 0, days == 0, nil
	}
	tier, err := e.discountRecord(ctx, "MembershipTier", tierID)
	if err != nil {
		return 0, false, err
	}
	if tier == nil || conv.ToBool(tier["archived"]) {
		return 0, days == 0, nil
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(tier["status"]))); status != "" && status != "active" {
		return 0, days == 0, nil
	}
	rule, err := e.membershipRule(ctx, customerID, tier, days)
	if err != nil {
		return 0, false, err
	}
	return rule.Discount(tier), days == 0 || rule.Covers(days), nil
}

// membershipRule asks the company's own tier rule about a customer once per
// request: every line of a cart has the same answer.
func (e *PricingEngine) membershipRule(ctx context.Context, customerID string, tier map[string]any, daysExpired int) (membershiprule.Result, error) {
	cache := pricingRequestCacheFrom(ctx)
	key := customerID + "\x00" + conv.AsString(tier["id"]) + "\x00" + strconv.Itoa(daysExpired)
	if rule, ok := cache.membershipRule(key); ok {
		return rule, nil
	}
	customer, err := e.getCachedEntity(ctx, "Customer", customerID)
	if apperr.IsClientStatus(err) {
		return membershiprule.Result{}, nil
	}
	if err != nil {
		return membershiprule.Result{}, err
	}
	rule := membershiprule.Evaluate(ctx, membershiprule.InputFor(customer, tier, daysExpired))
	cache.storeMembershipRule(key, rule)
	return rule, nil
}

// applyCustomerGroupDiscount applies the customer's group discount
// (CustomerGroup.discount_percentage) of an active group. A B2B tier or a
// membership tier, when the customer has one, decides instead.
func (e *PricingEngine) applyCustomerGroupDiscount(ctx context.Context, groupID string, basePrice float64) (float64, bool, error) {
	if basePrice <= 0 || e.repo == nil || strings.TrimSpace(groupID) == "" {
		return basePrice, false, nil
	}
	group, err := e.discountRecord(ctx, "CustomerGroup", groupID)
	if err != nil || group == nil || conv.ToBool(group["archived"]) {
		return basePrice, false, err
	}
	if active, ok := group["is_active"].(bool); ok && !active {
		return basePrice, false, nil
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(group["status"]))); status != "" && status != "active" {
		return basePrice, false, nil
	}
	price, used := percentDiscountedPrice(basePrice, conv.ToFloat64(group["discount_percentage"]))
	return price, used, nil
}
