package authcore

import "testing"

// Managers are granted the plural B2B keys (b2bcontracts, b2btiers), while
// the entity API and the contract functions check the entity's own name
// (b2bcontract, B2bContract). Every spelling must resolve to the granted
// key, or managers see the screens and get a 403 on every call.
func TestB2BGrantsResolveForEveryResourceSpelling(t *testing.T) {
	contracts := []string{"b2bcontract", "B2bContract", "b2b_contracts", "b2bcontracts"}
	tiers := []string{"b2btier", "B2bTier", "b2b_tiers", "b2btiers"}
	for _, res := range contracts {
		for _, action := range []Action{ActionView, ActionCreate, ActionEdit} {
			if !HasPermission("manager", res, action) {
				t.Errorf("manager should have %s %s", res, action)
			}
		}
		if got := NormalizeResource(res); got != "b2bcontracts" {
			t.Errorf("NormalizeResource(%q) = %q, want b2bcontracts", res, got)
		}
	}
	for _, res := range tiers {
		for _, action := range []Action{ActionView, ActionCreate, ActionEdit} {
			if !HasPermission("manager", res, action) {
				t.Errorf("manager should have %s %s", res, action)
			}
		}
		if got := NormalizeResource(res); got != "b2btiers" {
			t.Errorf("NormalizeResource(%q) = %q, want b2btiers", res, got)
		}
	}
	for _, res := range append(append([]string{}, contracts...), tiers...) {
		if HasPermission("cashier", res, ActionEdit) {
			t.Errorf("cashier must not edit %s", res)
		}
	}
}
