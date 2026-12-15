package pluginkit

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestNewHost_AllowsUnprovidedKnownUsesCapability(t *testing.T) {
	manifests := []Manifest{
		New("consumer").
			Title("Consumer").
			MountAtRoot().
			EnabledByDefault().
			CatalogStatus("production").
			Uses(Capability(plugincaps.CapWorkflow)).
			Build(),
	}

	h, err := NewHost(manifests)
	if err != nil {
		t.Fatalf("expected NewHost to allow known unprovided Uses capability, got: %v", err)
	}
	if got, ok := h.Get("consumer"); !ok || !got.MountAtRoot || got.Core || got.CatalogStatus != "production" {
		t.Fatalf("unexpected manifest flags: ok=%v manifest=%+v", ok, got)
	}
}

func TestNewHost_StillRejectsUnknownUnprovidedUsesCapability(t *testing.T) {
	manifests := []Manifest{
		New("consumer").
			Title("Consumer").
			Uses(Capability("nobody.provides")).
			Build(),
	}
	if _, err := NewHost(manifests); err == nil {
		t.Fatal("expected NewHost to reject unknown unprovided Uses capability")
	}
}
