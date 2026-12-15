package pluginkit

import "testing"

func TestProviderRegistry_IsInstanceScoped(t *testing.T) {
	defaultBefore := len(DefaultProviderRegistry().All())

	reg := NewProviderRegistry()
	reg.RegisterNamed("", nil)

	if got := len(reg.All()); got != 1 {
		t.Fatalf("instance registry count=%d want 1", got)
	}
	if got := len(DefaultProviderRegistry().All()); got != defaultBefore {
		t.Fatalf("default registry count=%d want %d", got, defaultBefore)
	}
}

func TestSetDefaultProviderRegistryForTest_UsesReplacementRegistry(t *testing.T) {
	original := DefaultProviderRegistry()
	t.Cleanup(func() { SetDefaultProviderRegistryForTest(original) })

	replacement := NewProviderRegistry()
	SetDefaultProviderRegistryForTest(replacement)
	RegisterNamedProvider("test", nil)

	if got := len(GetRegisteredProviders()); got != 1 {
		t.Fatalf("registered providers=%d want 1", got)
	}
	if got := len(replacement.All()); got != 1 {
		t.Fatalf("replacement registry count=%d want 1", got)
	}
}

func TestProviderRegistry_AllReturnsCopy(t *testing.T) {
	reg := NewProviderRegistry()
	reg.RegisterNamed("", func(ServiceDeps, any) Module { return nil })

	all := reg.All()
	all[0] = nil

	again := reg.All()
	if again[0] == nil {
		t.Fatal("expected All() to return a copy that does not mutate stored providers")
	}
}
