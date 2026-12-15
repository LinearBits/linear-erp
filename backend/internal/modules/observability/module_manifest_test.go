package observability_test

import (
	"testing"

	_ "github.com/LinearBits/linear-erp/internal/modules/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestModuleIntegrationManifestRegistered(t *testing.T) {
	assertModuleManifestRegistered(t, "observability")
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
