package types

import "testing"

func TestUserStatusBlocksAuthentication(t *testing.T) {
	for _, s := range []string{"suspended", "inactive", "deleted", "terminated", "deactivated", "banned", "locked", " Disabled "} {
		if !StatusBlocksAuthentication(s) {
			t.Errorf("status %q should block authentication", s)
		}
	}
	for _, s := range []string{"active", "", "pending_verification"} {
		if StatusBlocksAuthentication(s) {
			t.Errorf("status %q should not block authentication", s)
		}
	}
}
