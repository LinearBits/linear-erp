package pluginkit

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// fakePort is a minimal capability service used to exercise typed resolution.
type fakePort interface{ Ping() string }

type fakePortImpl struct{}

func (fakePortImpl) Ping() string { return "pong" }

const capFake = "test.fake"

type stubAuthPort struct{}

func (stubAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (stubAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return nil
}

func (stubAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

func (stubAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (stubAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (stubAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (stubAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (stubAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

func registerTestAuth(reg ServiceRegistry) {
	reg.Register(plugincaps.CapAuthorization, stubAuthPort{})
}

func TestHasAndRegisteredCapabilities(t *testing.T) {
	reg := NewServiceRegistry()
	if reg.Has(capFake) {
		t.Fatalf("Has(%q) = true before registration", capFake)
	}
	reg.Register(capFake, fakePortImpl{})
	if !reg.Has(capFake) {
		t.Fatalf("Has(%q) = false after registration", capFake)
	}

	reg.Register("test.other", fakePortImpl{})
	caps := reg.RegisteredCapabilities()
	if len(caps) != 2 {
		t.Fatalf("RegisteredCapabilities len = %d, want 2 (%v)", len(caps), caps)
	}
	// Sorted output: "test.fake" < "test.other".
	if caps[0] != capFake || caps[1] != "test.other" {
		t.Fatalf("RegisteredCapabilities not sorted: %v", caps)
	}
}

func TestResolve_Success(t *testing.T) {
	reg := NewServiceRegistry()
	reg.Register(capFake, fakePortImpl{})

	got, err := Resolve[fakePort](context.Background(), reg, capFake)
	if err != nil {
		t.Fatalf("Resolve err: %v", err)
	}
	if got.Ping() != "pong" {
		t.Fatalf("Ping() = %q, want pong", got.Ping())
	}
}

func TestResolve_MissingReturnsError(t *testing.T) {
	reg := NewServiceRegistry()
	if _, err := Resolve[fakePort](context.Background(), reg, capFake); err == nil {
		t.Fatal("Resolve on empty registry: expected error, got nil")
	}
}

func TestResolve_WrongTypeReturnsError(t *testing.T) {
	reg := NewServiceRegistry()
	// Register a service that does NOT implement fakePort.
	reg.Register(capFake, struct{}{})
	if _, err := Resolve[fakePort](context.Background(), reg, capFake); err == nil {
		t.Fatal("Resolve on wrong-type service: expected error, got nil")
	}
}

// buildHost wraps a few manifests into a Host.
func buildHost(t *testing.T, ms ...Manifest) *Host {
	t.Helper()
	h, err := NewHost(ms)
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}
	return h
}

func TestValidateManifestRegistry_AllRegistered(t *testing.T) {
	provider := New("provider").Title("Provider").
		Provides(Capability(capFake)).Build()
	consumer := New("consumer").Title("Consumer").Core().
		Requires(Capability(capFake)).Build()
	host := buildHost(t, provider, consumer)

	reg := NewServiceRegistry()
	reg.Register(capFake, fakePortImpl{})
	registerTestAuth(reg)

	if err := ValidateManifestRegistry(context.Background(), host, reg); err != nil {
		t.Fatalf("ValidateManifestRegistry: unexpected error: %v", err)
	}
}

func TestValidateManifestRegistry_CoreInSetUnregisteredFails(t *testing.T) {
	// provider declares the cap (in-set provider) but it was NEVER registered at
	// runtime, and a CORE plugin requires it → guaranteed-broken → hard error.
	provider := New("provider").Title("Provider").
		Provides(Capability(capFake)).Build()
	consumer := New("consumer").Title("Consumer").Core().
		Requires(Capability(capFake)).Build()
	host := buildHost(t, provider, consumer)

	reg := NewServiceRegistry() // capFake intentionally NOT registered
	registerTestAuth(reg)
	err := ValidateManifestRegistry(context.Background(), host, reg)
	if err == nil {
		t.Fatal("ValidateManifestRegistry: expected hard error for core in-set unregistered cap, got nil")
	}
}

func TestValidateManifestRegistry_NonDefaultInSetUnregisteredFails(t *testing.T) {
	// Every plugin is compiled in, so an optional plugin's requirement must be
	// registered as well.
	provider := New("provider").Title("Provider").
		Provides(Capability(capFake)).Build()
	consumer := New("consumer").Title("Consumer"). // not Core, not EnabledByDefault
							Requires(Capability(capFake)).Build()
	host := buildHost(t, provider, consumer)

	reg := NewServiceRegistry() // capFake NOT registered
	registerTestAuth(reg)
	if err := ValidateManifestRegistry(context.Background(), host, reg); err == nil {
		t.Fatal("ValidateManifestRegistry: an optional plugin's unregistered requirement must fail boot")
	}
}

func TestValidateCriticalCapabilities_RequiresAuth(t *testing.T) {
	if err := ValidateCriticalCapabilities(NewServiceRegistry()); err == nil {
		t.Fatal("expected error when auth capability missing")
	}
	reg := NewServiceRegistry()
	registerTestAuth(reg)
	if err := ValidateCriticalCapabilities(reg); err != nil {
		t.Fatalf("ValidateCriticalCapabilities: %v", err)
	}
}

func TestOriginPluginAndDeregister(t *testing.T) {
	reg := NewServiceRegistry()
	reg.RegisterWithOrigin("cap.a", "plugin-a", fakePortImpl{})
	reg.RegisterWithOrigin("cap.c", "plugin-b", fakePortImpl{})

	if origin, ok := reg.OriginPlugin("cap.a"); !ok || origin != "plugin-a" {
		t.Fatalf("OriginPlugin(cap.a) = %q, %v; want plugin-a, true", origin, ok)
	}
	reg.Deregister("cap.c")
	if reg.Has("cap.c") {
		t.Fatal("Deregister should remove cap.c")
	}
}
