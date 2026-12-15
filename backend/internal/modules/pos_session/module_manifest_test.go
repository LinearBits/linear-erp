package possession_test

import (
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/pos_session"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestModuleIntegrationManifestRegistered(t *testing.T) {
	assertModuleManifestRegistered(t, "pos_session")
}

func TestModuleIntegrationManifestDeclaresRuntimeCapabilities(t *testing.T) {
	for _, manifest := range pluginkit.All() {
		if manifest.ID != "pos_session" {
			continue
		}
		requires := make(map[pluginkit.Capability]bool, len(manifest.Requires))
		for _, capability := range manifest.Requires {
			requires[capability] = true
		}
		for _, capability := range []string{
			plugincaps.CapAuthorization,
			plugincaps.CapUserLookup,
		} {
			if !requires[pluginkit.Capability(capability)] {
				t.Errorf("manifest %q requires = %v, want %q", manifest.ID, manifest.Requires, capability)
			}
		}
		return
	}
	t.Fatal("manifest \"pos_session\" not registered")
}

func assertModuleManifestRegistered(t *testing.T, moduleID string) {
	t.Helper()
	for _, manifest := range pluginkit.All() {
		if manifest.ID != moduleID {
			continue
		}
		if manifest.Title == "" || manifest.Version == "" {
			t.Fatalf("manifest %q missing title or version", moduleID)
		}
		return
	}
	t.Fatalf("manifest %q not registered", moduleID)
}
