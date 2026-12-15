package rolelevel

import "testing"

// A workspace administrator may add another tenant_admin, but never grants
// any role at or above that, and CanAssign (change, revoke) is unchanged.
func TestCanGrantLetsWorkspaceAdminsAddATenantAdmin(t *testing.T) {
	cases := []struct {
		caller, target string
		want           bool
	}{
		{"tenant_admin", "tenant_admin", true},
		{"owner", "tenant_admin", true},
		{"admin", "tenant_admin", true},
		{"company_admin", "tenant_admin", false},
		{"manager", "tenant_admin", false},
		{"tenant_admin", "owner", false},
		{"tenant_admin", "admin", false},
		{"tenant_admin", "platform_admin", false},
		{"tenant_admin", "company_admin", true},
		{"company_admin", "company_admin", false},
	}
	for _, tc := range cases {
		if got := CanGrant(tc.caller, tc.target); got != tc.want {
			t.Fatalf("CanGrant(%q, %q) = %v want %v", tc.caller, tc.target, got, tc.want)
		}
	}
	if CanAssign("tenant_admin", "tenant_admin") {
		t.Fatal("CanAssign must still refuse a peer tenant_admin change")
	}
}

func TestCanAssignMatrix(t *testing.T) {
	cases := []struct {
		caller, target string
		want           bool
	}{
		{"platform_admin", "tenant_admin", true},
		{"platform_admin", "cashier", true},
		{"platform_admin", "invented_privileged_role", false},
		{"tenant_admin", "company_admin", true},
		{"tenant_admin", "tenant_admin", false},
		{"company_admin", "manager", true},
		{"company_admin", "company_admin", false},
		// "admin" carries workspace-owner authority: granted like tenant_admin.
		{"tenant_admin", "admin", false},
		{"company_admin", "admin", false},
		{"platform_admin", "admin", true},
		{"admin", "company_admin", true},
		{"manager", "cashier", true},
		{"manager", "manager", false},
		{"cashier", "viewer", true},
		{"cashier", "manager", false},
		{"viewer", "cashier", false},
		{"unknown_role", "cashier", false},
		{"manager", "", true},
	}
	for _, tc := range cases {
		if got := CanAssign(tc.caller, tc.target); got != tc.want {
			t.Fatalf("CanAssign(%q, %q) = %v want %v", tc.caller, tc.target, got, tc.want)
		}
	}
}
