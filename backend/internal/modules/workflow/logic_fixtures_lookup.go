package workflow

import "encoding/json"

var embeddedGoldenFixtureJSON = map[string][]byte{
	"pricing.resolve":             pricingResolveFixturesJSON,
	"promotions.stack_policy":     promotionsStackPolicyFixturesJSON,
	"loyalty.calculate":           loyaltyCalculateFixturesJSON,
	"loyalty.validate_redemption": loyaltyValidateRedemptionFixturesJSON,
	"sales.credit_check":          salesCreditCheckFixturesJSON,
	"promotions.apply":            promotionsApplyFixturesJSON,
	"pos.checkout.validate":       posCheckoutValidateFixturesJSON,
	"pos.return.policy":           posReturnPolicyFixturesJSON,
	"approval.route":              approvalRouteFixturesJSON,
	"pos.session.open":            posSessionOpenFixturesJSON,
	"pos.session.close":           posSessionCloseFixturesJSON,
	"pos.overring.policy":         posOverringPolicyFixturesJSON,
	"sales.discount_approval":     salesDiscountApprovalFixturesJSON,
}

func unmarshalGoldenFixtures(raw []byte) ([]logicGoldenFixture, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var fixtures []logicGoldenFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		return nil, err
	}
	return fixtures, nil
}
