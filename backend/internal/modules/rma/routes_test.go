package rma_test

import (
	"testing"

	rma "github.com/LinearBits/linear-erp/internal/modules/rma"
	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPluginSpec(t *testing.T) {
	spec := rmatypes.PluginSpec()
	if spec.ID != "rma" {
		t.Fatalf("expected ID %q, got %q", "rma", spec.ID)
	}
	want := []struct{ name, table string }{
		{rmatypes.EntityRmaRequest, "rma_requests"},
		{rmatypes.EntityRmaItem, "rma_items"},
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entities = %d, want %d", len(spec.Entities), len(want))
	}
	for i, e := range spec.Entities {
		if e.Name != want[i].name || e.Table != want[i].table {
			t.Fatalf("entity[%d] = %s/%s, want %s/%s", i, e.Name, e.Table, want[i].name, want[i].table)
		}
	}
	for _, e := range spec.Entities {
		if e.ReadOnly {
			t.Fatalf("%s is read-only; RMA requests and items are created through the entity API", e.Name)
		}
	}
	if restricted := spec.Entities[0].RestrictedFields; len(restricted) == 0 || restricted[0] != "status" {
		t.Fatalf("RmaRequest RestrictedFields = %v, want status first", restricted)
	}
	mod := rma.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	if mod.Name() != spec.ID || mod.Manifest().ID != spec.ID {
		t.Fatalf("module/manifest ID = %q/%q, want %q", mod.Name(), mod.Manifest().ID, spec.ID)
	}
}
