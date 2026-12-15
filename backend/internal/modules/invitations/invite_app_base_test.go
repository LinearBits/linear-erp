package invitations

import "testing"

func TestInviteAppBase_PrefersTheAppOrigin(t *testing.T) {
	if got := inviteAppBase("http://localhost:5201", "localhost"); got != "http://localhost:5201" {
		t.Errorf("got %q, want the app origin", got)
	}
	if got := inviteAppBase("", "linearbits.com"); got != "linearbits.com" {
		t.Errorf("got %q, want the base domain", got)
	}
}
