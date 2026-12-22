package pluginkit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// gateHost builds a Host with a provider of capFake, a consumer that declares
// it and an outsider that does not, installs it as the active Host and
// removes it when the test ends.
func gateHost(t *testing.T) *Host {
	t.Helper()
	provider := New("provider").Title("Provider").Provides(Capability(capFake)).Build()
	consumer := New("consumer").Title("Consumer").Requires(Capability(capFake)).Build()
	optional := New("optional").Title("Optional").Uses(Capability(capFake)).Build()
	outsider := New("outsider").Title("Outsider").Build()
	h, err := NewHost([]Manifest{provider, consumer, optional, outsider})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}
	SetActiveHost(h)
	t.Cleanup(func() { SetActiveHost(nil) })
	return h
}

func tenantCtx(id string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: id})
}

// A port built before its provider registers resolves once the provider is
// registered: modules are built before any module registers capabilities.
func TestPort_ResolvesProviderRegisteredAfterConstruction(t *testing.T) {
	reg := NewServiceRegistry()
	port := NewPort(reg, CapabilityRef[fakePort](capFake))

	if _, err := port.Resolve(context.Background()); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("before registration: err = %v, want ErrCapabilityUnavailable", err)
	}
	reg.Register(capFake, fakePortImpl{})
	got, err := port.Resolve(context.Background())
	if err != nil || got.Ping() != "pong" {
		t.Fatalf("after registration: got %v, err %v", got, err)
	}
}

// The enablement gate runs on every call: a provider disabled for one tenant
// after an earlier successful resolve is refused for that tenant, and still
// served to others.
func TestResolve_EnablementGateAppliesToEveryCall(t *testing.T) {
	h := gateHost(t)
	var disabled atomic.Value
	disabled.Store("")
	h.SetEnablementGate(func(ctx context.Context, _ string) error {
		if tenant.FromContext(ctx).TenantID == disabled.Load().(string) {
			return ErrProviderDisabled
		}
		return nil
	})
	reg := NewServiceRegistry()
	reg.Register(capFake, fakePortImpl{})
	port := NewPort(ForPlugin(reg, "consumer"), CapabilityRef[fakePort](capFake))

	if _, err := port.Resolve(tenantCtx("t1")); err != nil {
		t.Fatalf("enabled: %v", err)
	}
	disabled.Store("t1")
	_, err := port.Resolve(tenantCtx("t1"))
	if !errors.Is(err, ErrProviderDisabled) || !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("disabled: err = %v, want ErrProviderDisabled and ErrCapabilityUnavailable", err)
	}
	if _, err := port.Resolve(tenantCtx("t2")); err != nil {
		t.Fatalf("other tenant: %v", err)
	}
}

// The requires gate rejects a capability the resolving plugin did not declare
// in Requires, Uses or Provides; platform code (an unbound registry) is not
// bound by a manifest.
func TestResolve_RequiresGateRejectsUndeclaredCapability(t *testing.T) {
	gateHost(t)
	reg := NewServiceRegistry()
	reg.Register(capFake, fakePortImpl{})
	ref := CapabilityRef[fakePort](capFake)

	for _, caller := range []string{"consumer", "optional", "provider"} {
		if _, err := ResolveCapability(context.Background(), ForPlugin(reg, caller), ref); err != nil {
			t.Fatalf("%s declares %s: %v", caller, capFake, err)
		}
	}
	if _, err := ResolveCapability(context.Background(), ForPlugin(reg, "outsider"), ref); !errors.Is(err, ErrRequiresNotDeclared) {
		t.Fatalf("outsider: err = %v, want ErrRequiresNotDeclared", err)
	}
	if _, err := ResolveCapability(context.Background(), ForPlugin(reg, "unknown"), ref); !errors.Is(err, ErrRequiresNotDeclared) {
		t.Fatalf("unknown plugin: err = %v, want ErrRequiresNotDeclared", err)
	}
	if _, err := ResolveCapability(context.Background(), reg, ref); err != nil {
		t.Fatalf("platform registry: %v", err)
	}
}

func TestNewHost_UsesMustNameAProvidedCapability(t *testing.T) {
	consumer := New("consumer").Title("Consumer").Uses(Capability("nobody.provides")).Build()
	if _, err := NewHost([]Manifest{consumer}); err == nil {
		t.Fatal("NewHost accepted a Uses entry no plugin provides")
	}
}

// A capability proxy returns the resolve error instead of degrading.
func TestCapabilityProxy_ReturnsResolveError(t *testing.T) {
	reg := NewServiceRegistry()
	lookup := CatalogLookupFromRegistry(reg)
	if _, err := lookup.GetProduct(context.Background(), "p1"); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("GetProduct: err = %v, want ErrCapabilityUnavailable", err)
	}
	post := FinancePostFromRegistry(reg)
	if _, err := post.PostJournalEntry(context.Background(), plugincaps.JournalEntryRequest{}); !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		t.Fatalf("PostJournalEntry: err = %v, want ErrCapabilityUnavailable", err)
	}
}

// Authorization methods without an error result fail closed when the
// capability cannot be resolved.
func TestAuthorizationProxy_FailsClosedWhenUnresolved(t *testing.T) {
	authz := AuthorizationFromRegistry(NewServiceRegistry())
	ctx := context.Background()
	if res := authz.Authorize(ctx, plugincaps.AuthorizeRequest{}); res.Allowed {
		t.Fatal("Authorize allowed without an authorization provider")
	}
	if err := authz.CheckPermission(ctx, "sale", plugincaps.ActionView); err == nil {
		t.Fatal("CheckPermission passed without an authorization provider")
	}
	if authz.PassesDataScope(ctx, "sale", map[string]any{"id": "s1"}) {
		t.Fatal("PassesDataScope passed without an authorization provider")
	}
	if got := authz.StripReadRestrictedFields(ctx, "sale", map[string]any{"total": 1}); len(got) != 0 {
		t.Fatalf("StripReadRestrictedFields = %v, want empty", got)
	}
	if !plugincaps.SeesPartOfCompany(ctx, authz, "sale") {
		t.Fatal("SeesPartOfCompany lets a company-wide figure through without an authorization provider")
	}
	filters := authz.ApplyDataScopeToFilters(ctx, "sale", map[string]any{"status": "open"})
	if filters["id"] != noRecordID || filters["status"] != "open" {
		t.Fatalf("ApplyDataScopeToFilters = %v, want the match-nothing id", filters)
	}
}
