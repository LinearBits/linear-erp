package app

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// TestDefaultEnabledSetIsDependencyConsistent guards the serviceregistry
// enablement gate: capability resolution is denied when the provider plugin is
// disabled for the tenant in ctx. Tenants with no explicit tenant_modules rows
// fall back to EffectiveEnabledByDefault, so the DEFAULT set must itself
// be dependency-consistent (every default-enabled plugin's DependsOn and
// Requires satisfied by default-enabled or core plugins) or fresh tenants
// would hit spurious capability denials.
func TestDefaultEnabledSetIsDependencyConsistent(t *testing.T) {
	host, _, err := bootstrapPlugins(context.TODO(), nil)
	if err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	for _, manifest := range host.Manifests() {
		if pluginkit.EffectiveEnabledByDefault(manifest) {
			t.Logf("default %s core=%v dependencies=%v requires=%v", manifest.ID, manifest.Core, manifest.DependsOn, manifest.Requires)
		}
	}
	if err := host.ValidateEnabledSet(func(id string) bool {
		m, ok := host.Get(id)
		return ok && pluginkit.EffectiveEnabledByDefault(m)
	}); err != nil {
		t.Fatalf("default enablement set is dependency-inconsistent: %v", err)
	}
}
