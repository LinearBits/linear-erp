package tickets_test

import (
	"strings"
	"testing"

	tickets "github.com/LinearBits/linear-erp/internal/modules/tickets"
	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPluginSpec(t *testing.T) {
	spec := ticketstypes.PluginSpec()
	if spec.ID != "tickets" {
		t.Fatalf("expected ID %q, got %q", "tickets", spec.ID)
	}
	want := []struct{ name, table string }{
		{ticketstypes.EntityTicket, "tickets"},
		{ticketstypes.EntityTicketComment, "ticket_comments"},
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entities = %d, want %d", len(spec.Entities), len(want))
	}
	for i, e := range spec.Entities {
		if e.Name != want[i].name || e.Table != want[i].table {
			t.Fatalf("entity[%d] = %s/%s, want %s/%s", i, e.Name, e.Table, want[i].name, want[i].table)
		}
	}
	mod := tickets.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	if mod.Name() != spec.ID || mod.Manifest().ID != spec.ID {
		t.Fatalf("module/manifest ID = %q/%q, want %q", mod.Name(), mod.Manifest().ID, spec.ID)
	}
}

// status and resolved_at change only through the lifecycle functions, the
// ticket number is assigned on create, and the replies record who answered
// when; generic writes strip them all.
func TestTicketManifestRestrictsLifecycleFields(t *testing.T) {
	mod := tickets.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	for _, e := range mod.Manifest().Entities {
		if e.Name != ticketstypes.EntityTicket {
			continue
		}
		want := []string{"status", "resolved_at", "ticket_number", "ticket_origin", "first_response_at", "last_reply_at", "last_reply_role", "reply_count"}
		if strings.Join(e.RestrictedFields, ",") != strings.Join(want, ",") {
			t.Fatalf("Ticket RestrictedFields = %v, want %v", e.RestrictedFields, want)
		}
		return
	}
	t.Fatal("Ticket entity missing from manifest")
}
