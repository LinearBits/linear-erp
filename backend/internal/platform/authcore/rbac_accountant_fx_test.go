package authcore

import "testing"

func TestAccountantManagesExchangeRatesButNotClosedPeriods(t *testing.T) {
	for _, action := range []Action{ActionView, ActionCreate, ActionEdit, ActionExport} {
		if !HasPermission("accountant", "exchangerate", action) {
			t.Errorf("accountant should have exchangerate %s", action)
		}
	}
	if !HasPermission("accountant", "exchange_rates", ActionEdit) {
		t.Error("exchange_rates alias should resolve to exchangerate")
	}
	if HasPermission("accountant", "exchangerate", ActionDelete) {
		t.Error("accountant must not delete exchange rates")
	}
	if !HasPermission("accountant", "fiscalperiod", ActionView) {
		t.Error("accountant posts journals and must see the fiscal periods")
	}
	if HasPermission("accountant", "fiscalperiod", ActionEdit) {
		t.Error("closing and reopening periods must stay with owner/admin")
	}
	if HasPermission("accountant", "fiscalperiod", ActionAdmin) {
		t.Error("posting into a soft-closed period must stay with owner/admin")
	}
	for _, role := range []string{"cashier", "sales_rep", "inventory_staff", "viewer"} {
		if HasPermission(role, "exchangerate", ActionEdit) {
			t.Errorf("%s must not edit exchange rates", role)
		}
	}
}

// The fiscal periods page and the journals page (which warns about a closed
// period) open for the read-only viewer, who cannot close a period.
func TestViewerSeesFiscalPeriodsReadOnly(t *testing.T) {
	if !HasPermission("viewer", "fiscalperiod", ActionView) {
		t.Error("viewer must see the fiscal periods")
	}
	if HasPermission("viewer", "fiscalperiod", ActionEdit) {
		t.Error("viewer must not change a fiscal period")
	}
}
