package workflow

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestGraphWithStoredTables(t *testing.T) {
	template := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		{ID: "in", Type: "logic-input", Metadata: map[string]string{"tableId": "source-table"}},
		{ID: "named", Type: "decision-table", Metadata: map[string]string{"tableId": " source-table ", "tableKey": "k"}},
		{ID: "own", Type: "decision-table", Metadata: map[string]string{"tableId": "platform-default"}},
		{ID: "other", Type: "decision-table", Metadata: map[string]string{"tableId": "not-in-the-template"}},
	}}

	got := graphWithStoredTables(template, map[string]string{"source-table": "stored-table", "platform-default": "stored-table"})

	want := []string{"source-table", "stored-table", "platform-default", "not-in-the-template"}
	for i, node := range got.Nodes {
		if node.Metadata["tableId"] != want[i] {
			t.Errorf("node %q names table %q, want %q", node.ID, node.Metadata["tableId"], want[i])
		}
	}
	if got.Nodes[1].Metadata["tableKey"] != "k" {
		t.Errorf("the other settings of a rebound node must stay, got %v", got.Nodes[1].Metadata)
	}
	if template.Nodes[1].Metadata["tableId"] != " source-table " {
		t.Errorf("the template must not be modified: it may be applied again, got %q", template.Nodes[1].Metadata["tableId"])
	}
}
