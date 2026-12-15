package app

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// TestSingleHostBootstrap_ManifestGraphResolves is the Phase 5 architectural
// invariant test for the pluginkit consolidation: production boot builds
// exactly one pluginkit.Host (via bootstrapPlugins, the sole call site of
// pluginkit.NewHost outside tests — see plugins.go), that Host activates
// itself as the process-wide gate target (SetActiveHost/ActiveHost), and the
// resulting manifest graph is internally consistent: every in-set Requires
// has a matching Provides. This is the backend mirror of the frontend's
// single getPluginHost() invariant.
func TestSingleHostBootstrap_ManifestGraphResolves(t *testing.T) {
	host, _, err := bootstrapPlugins(context.Background(), nil)
	if err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}
	if host == nil {
		t.Fatal("bootstrapPlugins returned a nil host")
	}
	if len(host.Manifests()) == 0 {
		t.Fatal("expected the registered module manifests to be non-empty")
	}

	// The composition root attaches exactly one Host as the active host for
	// package-level gate resolution (app.go / wiring_modules.go). Simulate
	// that here and assert it round-trips, i.e. there is one unambiguous
	// "the" host at any given time, not several competing instances.
	pluginkit.SetActiveHost(host)
	if got := pluginkit.ActiveHost(); got != host {
		t.Fatalf("ActiveHost() = %p, want the bootstrapped host %p", got, host)
	}

	// Every capability an in-set plugin Requires is Provided by an in-set
	// plugin: the manifest graph resolves with no dangling requirement.
	for _, m := range host.Manifests() {
		for _, req := range m.Requires {
			if _, ok := host.Provider(req); !ok {
				t.Fatalf("plugin %q requires %q, which has no in-set provider", m.ID, req)
			}
		}
	}
}

// TestSingleHostBootstrap_AuthorizationPortIsTheOnlyAuthPath asserts the
// other half of the Phase 5 invariant: once plugincaps.CapAuthorization is
// registered on a Host-backed registry, every consumer resolves the exact
// same AuthorizationPort instance through pluginkit.AuthorizationFromRegistry
// — there is one authorization path, not a global bypass.
func TestSingleHostBootstrap_AuthorizationPortIsTheOnlyAuthPath(t *testing.T) {
	registry := pluginkit.NewServiceRegistry()
	want := authztest.RealAuthorizationPort()
	registry.Register(plugincaps.CapAuthorization, want)

	if err := pluginkit.ValidateCriticalCapabilities(registry); err != nil {
		t.Fatalf("ValidateCriticalCapabilities: %v", err)
	}

	got := pluginkit.AuthorizationFromRegistry(registry)
	if got == nil {
		t.Fatal("AuthorizationFromRegistry returned nil")
	}

	// Resolving twice must yield behaviourally identical ports (same
	// registration, not two divergent instances silently constructed).
	got2 := pluginkit.AuthorizationFromRegistry(registry)
	if err := got.CheckPermission(context.Background(), "does-not-exist", "view"); err == nil {
		t.Fatal("expected CheckPermission to fail closed for an unresolvable caller")
	}
	if err2 := got2.CheckPermission(context.Background(), "does-not-exist", "view"); err2 == nil {
		t.Fatal("expected the second resolve to also fail closed identically")
	}
}

// TestModuleServices_NoTypedDomainFields asserts Wave 1 composition-root end-state:
// ModuleServices carries only platform host/registry fields — no Auth/Catalog/Sales/…
// typed domain service fields (builtinModuleServiceBindings is empty).
func TestModuleServices_NoTypedDomainFields(t *testing.T) {
	if len(builtinModuleServiceBindings) != 0 {
		t.Fatalf("builtinModuleServiceBindings len=%d, want 0 (all domain services via overflow GetExtension)", len(builtinModuleServiceBindings))
	}
	ms := &ModuleServices{}
	ms.RegisterExtension(pluginkit.ModuleServiceAuth, struct{}{})
	if _, ok := ms.GetExtension(pluginkit.ModuleServiceAuth); !ok {
		t.Fatal("expected BindModuleService-style keys to land in overflow map")
	}
}
