package logic

import (
	"context"
)

type logicOutputMapper func(ctx context.Context, service *Service, input, zenOut map[string]any) (map[string]any, error)

var outputMapperRegistry = map[string]logicOutputMapper{
	"pricing.resolve": func(_ context.Context, _ *Service, input, zenOut map[string]any) (map[string]any, error) {
		return mapPricingResolveOutput(input, zenOut), nil
	},
	"promotions.stack_policy": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPromotionsStackPolicyOutput(zenOut), nil
	},
	"loyalty.calculate": func(_ context.Context, _ *Service, input, zenOut map[string]any) (map[string]any, error) {
		return mapLoyaltyCalculateOutput(input, zenOut), nil
	},
	"loyalty.validate_redemption": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapLoyaltyValidateRedemptionOutput(zenOut), nil
	},
	"sales.credit_check": func(_ context.Context, _ *Service, input, zenOut map[string]any) (map[string]any, error) {
		return mapSalesCreditCheckOutput(input, zenOut), nil
	},
	"promotions.apply": func(_ context.Context, _ *Service, input, zenOut map[string]any) (map[string]any, error) {
		return mapPromotionsApplyOutput(input, zenOut), nil
	},
	"pos.checkout.validate": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPOSCheckoutValidateOutput(zenOut), nil
	},
	"pos.return.policy": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPOSReturnPolicyOutput(zenOut), nil
	},
	"approval.route": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapApprovalRouteOutput(zenOut), nil
	},
	"pos.session.open": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPOSSessionOpenOutput(zenOut), nil
	},
	"pos.session.close": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPOSSessionCloseOutput(zenOut), nil
	},
	"pos.overring.policy": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapPOSOverringPolicyOutput(zenOut), nil
	},
	"sales.discount_approval": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapSalesDiscountApprovalOutput(zenOut), nil
	},
	"commissions.calculate": func(_ context.Context, _ *Service, _, zenOut map[string]any) (map[string]any, error) {
		return mapCommissionsCalculateOutput(zenOut), nil
	},
}

// MapLogicOutput turns a decision-table result into the rule's output. A guard
// rule whose result carries no decision is an error (see guardDecisionFields).
func (s *Service) MapLogicOutput(ctx context.Context, logicKey string, input, zenOut map[string]any) (map[string]any, error) {
	if err := requireDecision(logicKey, zenOut); err != nil {
		return nil, err
	}
	if mapper, ok := outputMapperRegistry[logicKey]; ok {
		return mapper(ctx, s, input, zenOut)
	}
	// Default passthrough for unmapped logic keys (BE-064 / BE-065): return zenOut as-is.
	// Extended catalog keys without dedicated mappers include finance.payment_terms,
	// promotions.gift_card.rules and pricing.min_price_guard — callers treat values
	// as loosely typed Zen output.
	if zenOut == nil {
		return map[string]any{}, nil
	}
	return zenOut, nil
}
