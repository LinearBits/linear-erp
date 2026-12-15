package rolelevel

import "testing"

func TestAssignmentLevelNormalizesKnownRoles(t *testing.T) {
	if got := AssignmentLevel(" Tenant_Admin "); got != 1 {
		t.Fatalf("AssignmentLevel() = %d, want 1", got)
	}
	if got := AssignmentLevel("platform_admin"); got != 0 {
		t.Fatalf("AssignmentLevel() = %d, want 0", got)
	}
	for _, role := range []string{"cashier", "pos_cashier", "pos_user"} {
		if got := AssignmentLevel(role); got != 5 {
			t.Fatalf("AssignmentLevel(%q) = %d, want 5", role, got)
		}
	}
}

func TestAssignmentLevelUnknownRolesAreLowestPrivilege(t *testing.T) {
	for _, role := range []string{"", "unknown", " owner "} {
		got := AssignmentLevel(role)
		if role == " owner " {
			if got != 1 {
				t.Fatalf("AssignmentLevel(%q) = %d, want 1", role, got)
			}
			continue
		}
		if got != 999 {
			t.Fatalf("AssignmentLevel(%q) = %d, want 999", role, got)
		}
	}
}
