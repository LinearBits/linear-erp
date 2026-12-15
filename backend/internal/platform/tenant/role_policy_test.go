package tenant

import "testing"

func TestPolicyRoleMapsTillMarkersToERPRoles(t *testing.T) {
	for in, want := range map[string]string{
		"pos_cashier":     "cashier",
		"pos_user":        "cashier",
		" POS_Supervisor": "supervisor",
		"pos_admin":       "company_admin",
		"cashier":         "cashier",
		"tenant_admin":    "tenant_admin",
		"":                "",
	} {
		if got := PolicyRole(in); got != want {
			t.Errorf("PolicyRole(%q) = %q, want %q", in, got, want)
		}
	}
}
