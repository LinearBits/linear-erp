package types

import "testing"

func TestReturnsPluginSpec(t *testing.T) {
	spec := PluginSpec()
	if spec.ID != "returns" {
		t.Fatalf("expected plugin id returns, got %q", spec.ID)
	}
	if len(spec.Entities) != 0 {
		t.Fatalf("expected no legacy entity registrations, got %d", len(spec.Entities))
	}
}
