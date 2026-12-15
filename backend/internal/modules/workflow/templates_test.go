package workflow

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// TestBuiltinTemplatesStructure validates that every built-in template is a
// well-formed graph: known node types, registered in the catalog, unique node
// ids and edges that reference existing node ids. This guards against typos in
// the hand-transcribed template definitions.
func TestBuiltinTemplatesStructure(t *testing.T) {
	specs := builtinTemplateSpecs()
	if len(specs) == 0 {
		t.Fatal("no built-in templates")
	}
	seenTemplate := make(map[string]bool, len(specs))
	for _, spec := range specs {
		if seenTemplate[spec.ID] {
			t.Fatalf("%s: template id defined twice", spec.ID)
		}
		seenTemplate[spec.ID] = true
		tpl := materializeTemplate(spec)
		ids := make(map[string]bool, len(tpl.Nodes))
		for _, n := range tpl.Nodes {
			if n.ID == "" || n.Type == "" {
				t.Fatalf("%s: node with empty id/type: %+v", tpl.ID, n)
			}
			if ids[n.ID] {
				t.Fatalf("%s: node id %q used twice", tpl.ID, n.ID)
			}
			ids[n.ID] = true
			if _, ok := nodes.Default.Lookup(n.Type); !ok {
				t.Fatalf("%s: node %s uses unregistered type %q", tpl.ID, n.ID, n.Type)
			}
			if len(n.Inputs) == 0 && len(n.Outputs) == 0 {
				t.Fatalf("%s: node %s materialized with no ports", tpl.ID, n.ID)
			}
		}
		edgeIDs := make(map[string]bool, len(tpl.Edges))
		for _, e := range tpl.Edges {
			if !ids[e.Source] {
				t.Fatalf("%s: edge from unknown node %q", tpl.ID, e.Source)
			}
			if !ids[e.Target] {
				t.Fatalf("%s: edge to unknown node %q", tpl.ID, e.Target)
			}
			if e.ID == "" || edgeIDs[e.ID] {
				t.Fatalf("%s: edge %s -> %s needs a unique id, got %q", tpl.ID, e.Source, e.Target, e.ID)
			}
			edgeIDs[e.ID] = true
		}
	}
}
