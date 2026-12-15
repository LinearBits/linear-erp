package timesheets_test

import (
	"testing"

	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
)

// TestPluginSpec verifies the plugin spec is well-formed.
func TestPluginSpec(t *testing.T) {
	spec := timesheetstypes.PluginSpec()
	if spec.ID == "" {
		t.Fatal("PluginSpec ID must not be empty")
	}
	if spec.Title == "" {
		t.Fatal("PluginSpec Title must not be empty")
	}
	if len(spec.Entities) == 0 {
		t.Fatal("PluginSpec must declare at least one entity")
	}
	for _, e := range spec.Entities {
		if e.Name == "" {
			t.Errorf("entity entry has empty Name: %+v", e)
		}
		if e.Table == "" {
			t.Errorf("entity %q has empty Table", e.Name)
		}
	}
}

// TestEntityConstants verifies that the entity name constants match the spec.
func TestEntityConstants(t *testing.T) {
	spec := timesheetstypes.PluginSpec()
	names := make(map[string]bool, len(spec.Entities))
	for _, e := range spec.Entities {
		names[e.Name] = true
	}
	for _, want := range []string{
		timesheetstypes.EntityTimesheet,
		timesheetstypes.EntityTimesheetEntry,
	} {
		if !names[want] {
			t.Errorf("constant %q not found in PluginSpec entities", want)
		}
	}
}
