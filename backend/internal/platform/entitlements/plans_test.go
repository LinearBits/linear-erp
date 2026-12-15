package entitlements

import "testing"

func TestLapsedPlanStatus(t *testing.T) {
	for _, status := range []string{"canceled", "unpaid", "past_due", "incomplete_expired", "CANCELED"} {
		if !LapsedPlanStatus(status) {
			t.Errorf("%q should be lapsed", status)
		}
	}
	for _, status := range []string{"active", "trialing", "paused", ""} {
		if LapsedPlanStatus(status) {
			t.Errorf("%q should not be lapsed", status)
		}
	}
}

func TestAlwaysOnModuleCodesIncludeShopEssentials(t *testing.T) {
	want := []string{"pos", "inventory", "sales", "billing", "accounting", "settings", "workflow", "hr", "reports"}
	have := map[string]bool{}
	for _, c := range alwaysOnModuleCodes {
		have[c] = true
	}
	for _, c := range want {
		if !have[c] {
			t.Errorf("missing always-on module %q", c)
		}
	}
}
