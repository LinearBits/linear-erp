package rolelevel

import "testing"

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
