package credentials

import "testing"

func TestRoleSatisfiesApproverFilter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		role, filter string
		want         bool
	}{
		{"manager", "manager_only", true},
		{"supervisor", "manager_only", false},
		{"supervisor", "approver", true},
		{"cashier", "approver", false},
		{"", "approver", false},
		{"Admin", "manager_only", true},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.role+"_"+tc.filter, func(t *testing.T) {
			t.Parallel()
			if got := roleSatisfiesApproverFilter(tc.role, tc.filter); got != tc.want {
				t.Fatalf("roleSatisfiesApproverFilter(%q,%q)=%v want %v", tc.role, tc.filter, got, tc.want)
			}
		})
	}
}
