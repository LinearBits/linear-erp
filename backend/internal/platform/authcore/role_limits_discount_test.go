package authcore

import "testing"

// The discount caps come from shared/rbac/manifest.yaml, the table the POS
// checks against too; tenant-admin aliases share tenant_admin's cap and
// unlisted roles may give no manual discount.
func TestGetRoleLimitsDiscountCaps(t *testing.T) {
	for role, want := range map[string]float64{
		"tenant_admin": 100, "owner": 100, "company_admin": 100, "manager": 50,
		"supervisor": 25, "cashier": 10, "pos_cashier": 10, "sales_rep": 15,
		"accountant": 0, "viewer": 0, "unknown-role": 0,
	} {
		if got := GetRoleLimits(role).MaxDiscountPercent; got != want {
			t.Errorf("%s: MaxDiscountPercent = %v, want %v", role, got, want)
		}
	}
}

// TestGetRoleLimits_DiscountTier: the till tier whose Settings → POS discount
// cap applies; till-session markers share their tier, other roles have none.
func TestGetRoleLimits_DiscountTier(t *testing.T) {
	for role, want := range map[string]string{
		"cashier": "cashier", "pos_cashier": "cashier", "pos_user": "cashier",
		"supervisor": "supervisor", "pos_supervisor": "supervisor", "manager": "manager",
		"company_admin": "", "tenant_admin": "", "sales_rep": "", "viewer": "", "made_up": "",
	} {
		if got := GetRoleLimits(role).DiscountTier; got != want {
			t.Errorf("GetRoleLimits(%q).DiscountTier = %q, want %q", role, got, want)
		}
	}
}
