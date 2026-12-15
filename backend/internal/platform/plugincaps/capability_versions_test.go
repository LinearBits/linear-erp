package plugincaps

import (
	"strings"
	"testing"
)

func TestCapVersionMarkers_AllCapabilitiesHaveSemver(t *testing.T) {
	seen := map[string]struct{}{}
	for _, cv := range AllCapabilityVersions() {
		if cv.Name == "" {
			t.Fatal("capability name must not be empty")
		}
		if _, dup := seen[cv.Name]; dup {
			t.Fatalf("duplicate capability %q", cv.Name)
		}
		seen[cv.Name] = struct{}{}
		if cv.Version == "" {
			t.Fatalf("capability %q missing version marker", cv.Name)
		}
		if !strings.Contains(cv.Version, ".") {
			t.Fatalf("capability %q version %q is not semver-like", cv.Name, cv.Version)
		}
	}
	if len(seen) < 30 {
		t.Fatalf("expected at least 30 capabilities, got %d", len(seen))
	}
}

func TestCapVersionMarkers_LookupKnownCapability(t *testing.T) {
	if got := CapabilityVersionFor(CapInventoryStock); got == "" {
		t.Fatal("expected version for inventory.stock")
	}
	if !IsKnownCapability(CapInventoryStock) {
		t.Fatal("expected IsKnownCapability true for inventory.stock")
	}
	if got := CapabilityVersionFor("unknown.cap"); got != "" {
		t.Fatalf("unknown cap should return empty, got %q", got)
	}
	if IsKnownCapability("unknown.cap") {
		t.Fatal("unknown cap should return IsKnownCapability false")
	}
}
