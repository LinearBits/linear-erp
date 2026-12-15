package scheduling

import (
	"slices"
	"testing"

	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
)

func TestModuleInit(t *testing.T) {
	spec := schedulingtypes.PluginSpec()
	if spec.ID != "scheduling" {
		t.Fatalf("unexpected plugin ID: %s", spec.ID)
	}
	if len(spec.Entities) == 0 {
		t.Fatal("expected at least one entity in scheduling spec")
	}
}

func TestPluginManifest(t *testing.T) {
	m := pluginManifest
	if m.ID == "" {
		t.Fatal("plugin manifest ID must not be empty")
	}
	for _, entity := range m.Entities {
		if entity.Name != schedulingtypes.EntitySchedule {
			continue
		}
		for _, field := range []string{"start_date", "end_date"} {
			if !slices.Contains(entity.AllowedSortFields, field) {
				t.Fatalf("schedule sort fields %v missing %s", entity.AllowedSortFields, field)
			}
		}
		return
	}
	t.Fatal("schedule entity missing from scheduling manifest")
}

func TestRoutes_EntityConstants(t *testing.T) {
	if schedulingtypes.EntityShift == "" {
		t.Fatal("EntityShift constant must not be empty")
	}
	if schedulingtypes.EntitySchedule == "" {
		t.Fatal("EntitySchedule constant must not be empty")
	}
}
