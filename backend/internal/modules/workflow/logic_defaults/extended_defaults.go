package logicdefaults

import _ "embed"

//go:embed finance_payment_terms.jdm.json
var FinancePaymentTermsJDM []byte

//go:embed pricing_min_price_guard.jdm.json
var PricingMinPriceGuardJDM []byte

//go:embed pricing_min_price_guard.graph.json
var PricingMinPriceGuardGraph []byte

//go:embed promotions_gift_card_rules.jdm.json
var PromotionsGiftCardRulesJDM []byte

//go:embed commissions_calculate.jdm.json
var CommissionsCalculateJDM []byte

//go:embed hr_leave_policy.jdm.json
var HRLeavePolicyJDM []byte

//go:embed inventory_reorder_policy.jdm.json
var InventoryReorderPolicyJDM []byte

//go:embed finance_payment_allocation.jdm.json
var FinancePaymentAllocationJDM []byte

// ExtendedPlatformDefaultTableJDM returns JDM for remaining extended catalog keys.
func ExtendedPlatformDefaultTableJDM(logicKey string) ([]byte, bool) {
	switch logicKey {
	case "finance.payment_terms":
		return FinancePaymentTermsJDM, len(FinancePaymentTermsJDM) > 0
	case "pricing.min_price_guard":
		return PricingMinPriceGuardJDM, len(PricingMinPriceGuardJDM) > 0
	case "promotions.gift_card.rules":
		return PromotionsGiftCardRulesJDM, len(PromotionsGiftCardRulesJDM) > 0
	case "commissions.calculate":
		return CommissionsCalculateJDM, len(CommissionsCalculateJDM) > 0
	case "hr.leave.policy":
		return HRLeavePolicyJDM, len(HRLeavePolicyJDM) > 0
	case "inventory.reorder.policy":
		return InventoryReorderPolicyJDM, len(InventoryReorderPolicyJDM) > 0
	case "finance.payment_allocation":
		return FinancePaymentAllocationJDM, len(FinancePaymentAllocationJDM) > 0
	default:
		return nil, false
	}
}

// ExtendedPlatformDefaultGraph returns graph bytes for extended keys that use hybrid/process graphs.
func ExtendedPlatformDefaultGraph(logicKey string) ([]byte, bool) {
	switch logicKey {
	case "pricing.min_price_guard":
		return PricingMinPriceGuardGraph, len(PricingMinPriceGuardGraph) > 0
	default:
		return nil, false
	}
}
