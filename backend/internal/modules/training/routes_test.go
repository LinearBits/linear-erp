package training_test

import (
	"testing"

	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
)

// TestPluginSpec verifies the training plugin spec is well-formed.
func TestPluginSpec(t *testing.T) {
	spec := trainingtypes.PluginSpec()
	if spec.ID != "training" {
		t.Errorf("expected plugin ID 'training', got %q", spec.ID)
	}
	if len(spec.Entities) == 0 {
		t.Error("expected at least one entity in training plugin spec")
	}
	for _, e := range spec.Entities {
		if e.Name == "" {
			t.Error("entity spec has empty Name")
		}
		if e.Table == "" {
			t.Errorf("entity %q has empty Table", e.Name)
		}
	}
}

// TestModuleInit verifies that the plugin spec is non-zero (module init guard).
func TestModuleInit(t *testing.T) {
	spec := trainingtypes.PluginSpec()
	if spec.ID == "" {
		t.Error("training plugin spec ID must not be empty")
	}
}

// TestRoutes verifies the entities declared by the training module are the expected ones.
func TestRoutes(t *testing.T) {
	spec := trainingtypes.PluginSpec()
	wantEntities := map[string]bool{
		trainingtypes.EntityTrainingCourse:     false,
		trainingtypes.EntityTrainingEnrollment: false,
	}
	for _, e := range spec.Entities {
		if _, ok := wantEntities[e.Name]; !ok {
			t.Errorf("unexpected entity %q in training spec", e.Name)
		}
		wantEntities[e.Name] = true
	}
	for name, found := range wantEntities {
		if !found {
			t.Errorf("expected entity %q not found in training spec", name)
		}
	}
}
