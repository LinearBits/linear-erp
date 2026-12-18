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

//go:embed budgeting_overage_policy.jdm.json
var BudgetingOveragePolicyJDM []byte

//go:embed inventory_adjustment_policy.jdm.json
var InventoryAdjustmentPolicyJDM []byte

//go:embed scheduling_roster_policy.jdm.json
var SchedulingRosterPolicyJDM []byte

//go:embed finance_expense_policy.jdm.json
var FinanceExpensePolicyJDM []byte

//go:embed purchasing_po_policy.jdm.json
var PurchasingPOPolicyJDM []byte

//go:embed timesheets_overtime_policy.jdm.json
var TimesheetsOvertimePolicyJDM []byte

//go:embed rma_eligibility_policy.jdm.json
var RmaEligibilityPolicyJDM []byte

//go:embed support_sla_policy.jdm.json
var SupportSLAPolicyJDM []byte

//go:embed bookings_cancellation_policy.jdm.json
var BookingsCancellationPolicyJDM []byte

//go:embed subscriptions_dunning_policy.jdm.json
var SubscriptionsDunningPolicyJDM []byte

//go:embed receiving_variance_policy.jdm.json
var ReceivingVariancePolicyJDM []byte

//go:embed tax_determine_rate.jdm.json
var TaxDetermineRateJDM []byte

//go:embed tips_guard_policy.jdm.json
var TipsGuardPolicyJDM []byte

//go:embed commissions_clawback_policy.jdm.json
var CommissionsClawbackPolicyJDM []byte

//go:embed reservations_seating_policy.jdm.json
var ReservationsSeatingPolicyJDM []byte

//go:embed memberships_tier_policy.jdm.json
var MembershipsTierPolicyJDM []byte

//go:embed finance_credit_note_policy.jdm.json
var FinanceCreditNotePolicyJDM []byte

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
	case "budgeting.overage_policy":
		return BudgetingOveragePolicyJDM, len(BudgetingOveragePolicyJDM) > 0
	case "inventory.adjustment_policy":
		return InventoryAdjustmentPolicyJDM, len(InventoryAdjustmentPolicyJDM) > 0
	case "scheduling.roster_policy":
		return SchedulingRosterPolicyJDM, len(SchedulingRosterPolicyJDM) > 0
	case "finance.expense_policy":
		return FinanceExpensePolicyJDM, len(FinanceExpensePolicyJDM) > 0
	case "purchasing.po_policy":
		return PurchasingPOPolicyJDM, len(PurchasingPOPolicyJDM) > 0
	case "timesheets.overtime_policy":
		return TimesheetsOvertimePolicyJDM, len(TimesheetsOvertimePolicyJDM) > 0
	case "rma.eligibility_policy":
		return RmaEligibilityPolicyJDM, len(RmaEligibilityPolicyJDM) > 0
	case "support.sla_policy":
		return SupportSLAPolicyJDM, len(SupportSLAPolicyJDM) > 0
	case "bookings.cancellation_policy":
		return BookingsCancellationPolicyJDM, len(BookingsCancellationPolicyJDM) > 0
	case "subscriptions.dunning_policy":
		return SubscriptionsDunningPolicyJDM, len(SubscriptionsDunningPolicyJDM) > 0
	case "receiving.variance_policy":
		return ReceivingVariancePolicyJDM, len(ReceivingVariancePolicyJDM) > 0
	case "tax.determine_rate":
		return TaxDetermineRateJDM, len(TaxDetermineRateJDM) > 0
	case "tips.guard_policy":
		return TipsGuardPolicyJDM, len(TipsGuardPolicyJDM) > 0
	case "commissions.clawback_policy":
		return CommissionsClawbackPolicyJDM, len(CommissionsClawbackPolicyJDM) > 0
	case "reservations.seating_policy":
		return ReservationsSeatingPolicyJDM, len(ReservationsSeatingPolicyJDM) > 0
	case "memberships.tier_policy":
		return MembershipsTierPolicyJDM, len(MembershipsTierPolicyJDM) > 0
	case "finance.credit_note_policy":
		return FinanceCreditNotePolicyJDM, len(FinanceCreditNotePolicyJDM) > 0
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
