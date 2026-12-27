package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func toFloat64(v any) float64 {
	return conv.ToFloat64(v)
}

const loyaltyValidateRedemptionLogicKey = "loyalty.validate_redemption"

// validateLoyaltyRedemption runs the company's loyalty.validate_redemption
// rule on the points a sale redeems, with the customer's balance and tier and
// what the points are worth at rate. A rule that refuses fails the sale with
// its reason; a rule that could not be evaluated fails it too, like
// pos.checkout.validate, rather than letting the policy go unchecked. The
// loyalty module still enforces the balance when it deducts the points.
func validateLoyaltyRedemption(ctx context.Context, repo plugincaps.CRUDPort, p saleParams, rate float64) error {
	if p.CustomerID == "" {
		return nil
	}
	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return apperr.BadRequest("invalid payment details")
	}
	if details.Loyalty.PointsRedeemed <= 0 {
		return nil
	}
	points := details.Loyalty.PointsRedeemed
	balance, tier := 0.0, ""
	account, err := customerLoyaltyAccount(ctx, repo, p.TenantID, p.CompanyID, p.CustomerID)
	if err != nil {
		return err
	}
	if account != nil {
		balance = conv.ToFloat64(account["total_points"])
		tier = strings.ToLower(strings.TrimSpace(conv.AsString(account["tier"])))
	}
	r := logicinvoke.Resolve(ctx, loyaltyValidateRedemptionLogicKey, map[string]any{
		"customer_id":      p.CustomerID,
		"points_to_redeem": points,
		"points_balance":   balance,
		"redemption_value": loyaltyCoverageValue(points, rate),
		"customer_tier":    tier,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return nil
	}
	if r.Error != "" || len(r.Output) == 0 {
		return logicinvoke.Refused(ctx, loyaltyValidateRedemptionLogicKey, apperr.Validation("loyalty redemption check unavailable"))
	}
	if valid, ok := r.Output["valid"].(bool); ok && !valid {
		reason := trimLogicString(r.Output["reason"])
		if reason == "" {
			reason = "this points redemption is not allowed"
		}
		return logicinvoke.Refused(ctx, loyaltyValidateRedemptionLogicKey, apperr.Validation(reason))
	}
	return nil
}
