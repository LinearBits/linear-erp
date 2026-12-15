package workflow

import (
	"testing"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// The catalog is derived from the registry: every registered node is listed
// under the category its type declares. The registry holds only what the
// studio offers, so nothing is hidden.
func TestCanvasCatalog_FollowsTheRegistry(t *testing.T) {
	types := nodes.Default.Types()
	if len(types) == 0 {
		t.Fatal("the node registry is empty")
	}
	listed := map[string]workflowcanvas.NodeCatalogEntry{}
	for _, entry := range workflowcanvas.BuildCanvasCatalog(types, nil).Nodes {
		listed[entry.Key] = entry
	}
	for _, nt := range types {
		entry, offered := listed[nt.ID]
		if !offered {
			t.Errorf("%s: registered but not in the catalog", nt.ID)
			continue
		}
		if entry.Category == "" || entry.Category != nt.Category {
			t.Errorf("%s: catalog category %q, declared %q", nt.ID, entry.Category, nt.Category)
		}
		if entry.Kind == "" {
			t.Errorf("%s: empty kind", nt.ID)
		}
	}
}
