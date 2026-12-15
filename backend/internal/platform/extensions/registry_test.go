package extensions

import (
	"testing"
)

func TestRegistryProvidersAreCopied(t *testing.T) {
	registry := NewRegistry()
	registry.RegisterProvider("discount", "provider-1")

	providers := registry.GetProviders("discount")
	providers[0] = "mutated"

	providers = registry.GetProviders("discount")
	if providers[0] != "provider-1" {
		t.Fatalf("GetProviders() leaked internal slice, got %#v", providers)
	}
}
