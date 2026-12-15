package templates

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestGraphWithCopiedTables(t *testing.T) {
	template := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		{ID: "in", Type: "logic-input"},
		{ID: "default", Type: "decision-table", Metadata: map[string]string{"tableId": "platform-default", "tableKey": "pricing.qty_breaks"}},
		{ID: "tenant", Type: "decision-table", Metadata: map[string]string{"tableId": "tenant-default"}},
		{ID: "unset", Type: "decision-table"},
		{ID: "explicit", Type: "decision-table", Metadata: map[string]string{"tableId": "tbl-kept"}},
		{ID: "out", Type: "logic-output", Metadata: map[string]string{"tableId": "platform-default"}},
	}}

	copied := graphWithCopiedTables(template, []string{"tbl-copy"})

	want := map[string]string{"default": "tbl-copy", "tenant": "tbl-copy", "unset": "tbl-copy", "explicit": "tbl-kept", "out": "platform-default"}
	for _, node := range copied.Nodes {
		if expected, ok := want[node.ID]; ok && node.Metadata["tableId"] != expected {
			t.Errorf("node %s: tableId = %q, want %q", node.ID, node.Metadata["tableId"], expected)
		}
	}
	if copied.Nodes[1].Metadata["tableKey"] != "pricing.qty_breaks" {
		t.Error("other node metadata must be kept")
	}
	if template.Nodes[1].Metadata["tableId"] != "platform-default" || template.Nodes[3].Metadata != nil {
		t.Error("the template graph must not be modified: it is shared with the resolver")
	}

	unchanged := graphWithCopiedTables(template, nil)
	if unchanged.Nodes[1].Metadata["tableId"] != "platform-default" {
		t.Error("without a copied table the nodes keep inheriting the template table")
	}
}
