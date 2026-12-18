package logicdefaults_test

import (
	"testing"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

func TestApplyDefaultContent_PricingResolve(t *testing.T) {
	empty := []byte(`{"nodes":[],"edges":[]}`)
	out := logicdefaults.ApplyDefaultContent("pricing.resolve", empty)
	if len(out) <= len(empty) {
		t.Fatal("expected platform default JDM for pricing.resolve")
	}
	unchanged := logicdefaults.ApplyDefaultContent("pricing.resolve", out)
	if string(unchanged) != string(out) {
		t.Fatal("non-empty graph should be preserved")
	}
}

func TestApplyDefaultContent_PromotionsStackPolicy(t *testing.T) {
	empty := []byte(`{"nodes":[],"edges":[]}`)
	out := logicdefaults.ApplyDefaultContent("promotions.stack_policy", empty)
	if len(out) <= len(empty) {
		t.Fatal("expected platform default JDM for promotions.stack_policy")
	}
}

func TestPlatformDefaultJDM_ValidatesWithZen(t *testing.T) {
	for _, key := range []string{
		"pricing.resolve",
		"promotions.stack_policy",
		"loyalty.calculate",
		"loyalty.validate_redemption",
		"sales.credit_check",
		"promotions.apply",
		"pos.checkout.validate",
		"pos.return.policy",
		"approval.route",
		"pos.session.open",
		"pos.session.close",
		"pos.overring.policy",
		"sales.discount_approval",
		"finance.payment_terms",
		"pricing.min_price_guard",
		"promotions.gift_card.rules",
		"commissions.calculate",
		"hr.leave.policy",
		"inventory.reorder.policy",
		"finance.payment_allocation",
		"budgeting.overage_policy",
		"inventory.adjustment_policy",
		"scheduling.roster_policy",
		"finance.expense_policy",
		"purchasing.po_policy",
		"timesheets.overtime_policy",
		"rma.eligibility_policy",
		"support.sla_policy",
		"bookings.cancellation_policy",
		"subscriptions.dunning_policy",
		"receiving.variance_policy",
		"tax.determine_rate",
		"tips.guard_policy",
		"commissions.clawback_policy",
		"reservations.seating_policy",
		"memberships.tier_policy",
		"finance.credit_note_policy",
	} {
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(key)
		if !ok {
			t.Fatalf("missing platform JDM for %q", key)
		}
		if err := logic.NewZen().ValidateJDM(jdm); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
}
