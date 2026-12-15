package types

import "testing"

func TestUserStatusBlocksAuthentication(t *testing.T) {
	for _, s := range []string{"suspended", "inactive", "deleted", "terminated", "deactivated", "banned", "locked", " Disabled ", "pending", "invited", "pending_verification"} {
		if !StatusBlocksAuthentication(s) {
			t.Errorf("status %q should block authentication", s)
		}
		if !StatusRevokesSessions(s) {
			t.Errorf("status %q should revoke sessions", s)
		}
	}
	for _, s := range []string{"active", "", " ACTIVE "} {
		if StatusBlocksAuthentication(s) {
			t.Errorf("status %q should not block authentication", s)
		}
	}
}
