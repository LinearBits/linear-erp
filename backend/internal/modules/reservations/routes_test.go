package reservations_test

import (
	"testing"

	reservations "github.com/LinearBits/linear-erp/internal/modules/reservations"
	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPluginSpec(t *testing.T) {
	spec := reservationstypes.PluginSpec()
	if spec.ID != "reservations" {
		t.Fatalf("expected ID %q, got %q", "reservations", spec.ID)
	}
	want := []struct{ name, table string }{
		{reservationstypes.EntityReservation, "reservations"},
		{reservationstypes.EntityTableLayout, "table_layouts"},
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entities = %d, want %d", len(spec.Entities), len(want))
	}
	for i, e := range spec.Entities {
		if e.Name != want[i].name || e.Table != want[i].table {
			t.Fatalf("entity[%d] = %s/%s, want %s/%s", i, e.Name, e.Table, want[i].name, want[i].table)
		}
	}
	if spec.Entities[0].ReadOnly {
		t.Fatal("reservations are created and edited through the entity API")
	}
	mod := reservations.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	if mod.Name() != spec.ID || mod.Manifest().ID != spec.ID {
		t.Fatalf("module/manifest ID = %q/%q, want %q", mod.Name(), mod.Manifest().ID, spec.ID)
	}
}
