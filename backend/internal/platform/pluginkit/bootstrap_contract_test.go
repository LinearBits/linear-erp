package pluginkit

import (
	"strings"
	"testing"
)

// GAP-101: duplicate manifest ID contract test.
func TestRegistry_Register_duplicateManifestID(t *testing.T) {
	reg := NewRegistry()
	reg.Register(Manifest{ID: "alpha", Title: "Alpha", Version: "1.0.0"})
	reg.Register(Manifest{ID: "alpha", Title: "Alpha Duplicate", Version: "1.0.0"})
	failed := reg.Failed()
	if err := failed["alpha"]; err == nil || !strings.Contains(err.Error(), "duplicate plugin id") {
		t.Fatalf("expected duplicate id error, got %v", err)
	}
	if len(reg.All()) != 1 {
		t.Fatalf("expected one manifest retained, got %d", len(reg.All()))
	}
}

// GAP-103: function collision contract test.
func TestRegistry_Register_functionCollision(t *testing.T) {
	reg := NewRegistry()
	reg.Register(Manifest{ID: "first", Title: "First", Version: "1.0.0", Functions: []string{"sharedFn"}})
	reg.Register(Manifest{ID: "second", Title: "Second", Version: "1.0.0", Functions: []string{"sharedFn"}})
	failed := reg.Failed()
	if err := failed["second"]; err == nil || !strings.Contains(err.Error(), "function collision") {
		t.Fatalf("expected function collision error, got %v", err)
	}
}

// GAP-104: deterministic host order test.
func TestNewHost_deterministicOrder(t *testing.T) {
	manifests := []Manifest{
		{ID: "b", Title: "B", Version: "1.0.0"},
		{ID: "a", Title: "A", Version: "1.0.0", DependsOn: []string{"b"}},
	}
	h1, err := NewHost(manifests)
	if err != nil {
		t.Fatalf("first host: %v", err)
	}
	h2, err := NewHost(manifests)
	if err != nil {
		t.Fatalf("second host: %v", err)
	}
	order1 := ids(h1.Manifests())
	order2 := ids(h2.Manifests())
	if strings.Join(order1, ",") != strings.Join(order2, ",") {
		t.Fatalf("host order not deterministic: %v vs %v", order1, order2)
	}
}

func ids(manifests []Manifest) []string {
	out := make([]string, len(manifests))
	for i, m := range manifests {
		out[i] = m.ID
	}
	return out
}
