package app

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestReconcileRegistries_AfterBootstrap(t *testing.T) {
	if _, _, err := bootstrapPlugins(context.Background(), nil); err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	problems := defaultEntityRegistryDriftProblems(entityregistry.DefaultRegistry())
	if len(problems) > 0 {
		t.Fatalf("entity registry drift after bootstrap (%d): %v", len(problems), problems)
	}
}

// TestBootstrapManifestParity verifies the plugin capability graph is internally
// consistent after bootstrap. Function RPC permission policies (DEF-060) are
// asserted in function_permission_boot_test.go; server boot also calls
// AssertFunctionRPCPolicies in app.go after registerModulesAndFunctions.
func TestBootstrapManifestParity(t *testing.T) {
	host, _, err := bootstrapPlugins(context.Background(), nil)
	if err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}
	if len(host.Manifests()) == 0 {
		t.Fatal("pluginkit.All() returned no manifests")
	}

	registry := pluginkit.NewServiceRegistry()
	stubMissingCapabilities(host, registry)

	ctx := context.Background()
	if err := pluginkit.ValidateManifestRegistry(ctx, host, registry); err != nil {
		t.Fatalf("ValidateManifestRegistry: %v", err)
	}
}
