package invitations

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestInvitationsManifest_DeclaresRouteCapabilities(t *testing.T) {
	required := make(map[string]bool, len(invitationsManifest.Requires))
	for _, capability := range invitationsManifest.Requires {
		required[string(capability)] = true
	}
	for _, capability := range []string{plugincaps.CapAuthorization, plugincaps.CapUserWrite, plugincaps.CapSystemLookup} {
		if !required[capability] {
			t.Fatalf("invitationsManifest.Requires missing %s", capability)
		}
	}
}
