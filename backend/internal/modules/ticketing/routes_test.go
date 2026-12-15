package ticketing_test

import (
	"testing"

	ticketing "github.com/LinearBits/linear-erp/internal/modules/ticketing"
	ticketingtypes "github.com/LinearBits/linear-erp/internal/modules/ticketing/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPluginSpec(t *testing.T) {
	spec := ticketingtypes.PluginSpec()
	if spec.ID != "ticketing" {
		t.Fatalf("expected ID %q, got %q", "ticketing", spec.ID)
	}
	want := []struct{ name, table string }{
		{ticketingtypes.EntityTicketType, "ticket_types"},
		{ticketingtypes.EntityIssuedTicket, "issued_tickets"},
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entities = %d, want %d", len(spec.Entities), len(want))
	}
	for i, e := range spec.Entities {
		if e.Name != want[i].name || e.Table != want[i].table {
			t.Fatalf("entity[%d] = %s/%s, want %s/%s", i, e.Name, e.Table, want[i].name, want[i].table)
		}
	}
	mod := ticketing.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	if mod.Name() != spec.ID || mod.Manifest().ID != spec.ID {
		t.Fatalf("module/manifest ID = %q/%q, want %q", mod.Name(), mod.Manifest().ID, spec.ID)
	}
}
