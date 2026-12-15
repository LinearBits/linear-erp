package app

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type mockModule struct {
	name string
}

func (m *mockModule) Name() string                        { return m.name }
func (m *mockModule) RegisterFunctions(registry any)      {}
func (m *mockModule) RegisterRoutes(r any)                {}
func (m *mockModule) RegisterPublicRoutes(r any)          {}
func (m *mockModule) RegisterSubscribers(bus *events.Bus) {}

type mockBackgroundModule struct {
	mockModule
	started bool
}

func (m *mockBackgroundModule) StartBackground(_ context.Context) {
	m.started = true
}

func TestStartBackgroundModules(t *testing.T) {
	reg := NewModuleRegistry()
	bg := &mockBackgroundModule{mockModule: mockModule{name: "bg-module"}}
	reg.Register(bg)
	reg.Register(&mockModule{name: "plain-module"})

	reg.startBackgroundModules(context.Background())

	if !bg.started {
		t.Fatal("expected BackgroundStarter module to receive StartBackground")
	}
}

func TestRegisterModule(t *testing.T) {
	// Clear registry for test if possible (not strictly necessary since we check for existence)
	initialCount := len(pluginkit.GetRegisteredProviders())

	pluginkit.RegisterNamedProvider("test-module", func(deps pluginkit.ServiceDeps, container any) Module {
		container.(*ModuleServices).RegisterExtension("test-ext", "test-value")
		return &mockModule{name: "test-module"}
	})

	providers := pluginkit.GetRegisteredProviders()
	if len(providers) != initialCount+1 {
		t.Errorf("expected %d providers, got %d", initialCount+1, len(providers))
	}

	// Build every registered provider against complete test ServiceDeps, as
	// production boot does.
	deps := depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	services := ModuleServices{}
	moduleRegistry := NewModuleRegistry()

	for _, provider := range providers {
		moduleRegistry.Register(provider(deps, &services))
	}

	found := false
	for _, name := range moduleRegistry.Names() {
		if name == "test-module" {
			found = true
			break
		}
	}

	if !found {
		t.Error("test-module was not found in registry after wiring")
	}

	val, ok := services.GetExtension("test-ext")
	if !ok || val != "test-value" {
		t.Errorf("expected extension 'test-ext' to be 'test-value', got %v", val)
	}
}

func TestRegisterModule_NilProvider(t *testing.T) {
	// Save existing providers
	oldProviders := pluginkit.GetRegisteredProviders()
	defer pluginkit.ResetProvidersForTest(oldProviders)

	// Set to only one nil provider
	pluginkit.ResetProvidersForTest([]pluginkit.ModuleProvider{
		func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
			return nil
		},
	})

	registry := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{Registry: registry})
	services := &ModuleServices{ServiceRegistry: registry}

	_, _, err := registerModulesAndFunctions(deps, services)
	if err == nil {
		t.Error("expected registerModulesAndFunctions to fail when a provider returns nil, but got no error")
	} else if !strings.Contains(err.Error(), "returned nil Module") {
		t.Errorf("expected error message to contain 'returned nil Module', got %v", err)
	}
}

type stubReportsGenerationPort struct {
	plugincaps.ReportsGenerationPort
}

func TestBootstrapLeafModuleHydration(t *testing.T) {
	oldProviders := pluginkit.GetRegisteredProviders()
	defer pluginkit.ResetProvidersForTest(oldProviders)

	pluginkit.ResetProvidersForTest([]pluginkit.ModuleProvider{
		func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
			deps.Registry.Register(plugincaps.CapReportsGeneration, &stubReportsGenerationPort{})
			return &mockModule{name: "reports"}
		},
	})

	registry := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{Registry: registry})
	services := &ModuleServices{ServiceRegistry: registry}

	_, _, err := registerModulesAndFunctions(deps, services)
	if err != nil {
		t.Fatalf("registerModulesAndFunctions: %v", err)
	}
	if !deps.Registry.Has(plugincaps.CapReportsGeneration) {
		t.Fatal("expected CapReportsGeneration registered via leaf module hydration")
	}
}

func TestRegisterExtension_BuiltinKeysUseOverflowMap(t *testing.T) {
	services := &ModuleServices{}
	services.RegisterExtension("auth", "not-an-auth-service")

	val, ok := services.GetExtension("auth")
	if !ok {
		t.Fatal("expected overflow registration for former builtin key")
	}
	if val != "not-an-auth-service" {
		t.Fatalf("got %v", val)
	}
}

func TestOrderedModules(t *testing.T) {
	// Create mock modules
	mA := &mockModule{name: "a"}
	mB := &mockModule{name: "b"}
	mC := &mockModule{name: "c"}
	mD := &mockModule{name: "d"}

	// Helper to collect names
	getNames := func(mods []pluginkit.Module) []string {
		names := make([]string, len(mods))
		for i, m := range mods {
			names[i] = m.Name()
		}
		return names
	}

	// 1. Without host (host == nil), modules should be sorted alphabetically by Name.
	// Input: [mB, mD, mC, mA] -> Expected: [mA, mB, mC, mD]
	input1 := []pluginkit.Module{mB, mD, mC, mA}
	res1 := orderedModules(input1, nil)
	if len(res1) != 4 || res1[0].Name() != "a" || res1[1].Name() != "b" || res1[2].Name() != "c" || res1[3].Name() != "d" {
		t.Errorf("expected [a, b, c, d] when host is nil, got order: %v", getNames(res1))
	}

	// 2. With host defining dependencies:
	// Let's say "b" depends on "a", and "c" depends on "b".
	// Topological order should be: "a", then "b", then "c".
	// "d" is not in the host graph, so it should be appended at the end.
	manifests := []pluginkit.Manifest{
		{ID: "c", Version: "1.0.0", Title: "C", DependsOn: []string{"b"}},
		{ID: "b", Version: "1.0.0", Title: "B", DependsOn: []string{"a"}},
		{ID: "a", Version: "1.0.0", Title: "A"},
	}

	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("failed to create plugin host: %v", err)
	}

	// Input: [mC, mD, mB, mA] -> Expected: [mA, mB, mC, mD] (topo sorted + remaining alphabetically)
	input2 := []pluginkit.Module{mC, mD, mB, mA}
	res2 := orderedModules(input2, host)
	if len(res2) != 4 || res2[0].Name() != "a" || res2[1].Name() != "b" || res2[2].Name() != "c" || res2[3].Name() != "d" {
		t.Errorf("expected [a, b, c, d] with host, got order: %v", getNames(res2))
	}
}

type warnCaptureHandler struct {
	warnings []string
}

func (h *warnCaptureHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn
}

func (h *warnCaptureHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Message == "function registry: duplicate registration dropped" {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "function" {
				h.warnings = append(h.warnings, a.Value.String())
			}
			return true
		})
	}
	return nil
}

func (h *warnCaptureHandler) WithAttrs(attrs []slog.Attr) slog.Handler { return h }
func (h *warnCaptureHandler) WithGroup(name string) slog.Handler       { return h }

func TestRegisterModulesAndFunctions_FullBoot_NoDuplicateFunctions(t *testing.T) {
	capture := &warnCaptureHandler{}
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(capture))
	defer slog.SetDefault(oldLogger)

	// Full production-shaped boot (wireModuleServices → registerModulesAndFunctions).
	funcRegistry := bootFunctionRegistryForTest(t)
	if funcRegistry == nil {
		t.Fatal("expected non-nil function registry from a full boot")
	}
	if len(funcRegistry.Names()) == 0 {
		t.Fatal("expected a full boot to register functions")
	}
	if len(capture.warnings) > 0 {
		t.Fatalf("duplicate function registrations: %v", capture.warnings)
	}
}
