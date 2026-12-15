package execution

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestExecuteNode_conditionalFork(t *testing.T) {
	reg := nodes.Default
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{{
			ID:   "if-1",
			Type: "logic:conditional-fork",
		}},
	}
	ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
		NodeID: "if-1",
		Inputs: map[string]any{
			"condition": true,
			"value":     "branch-a",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ne.Status != wftypes.StatusCompleted {
		t.Fatalf("status=%s err=%s", ne.Status, ne.Error)
	}
	if ne.Outputs["true"] != "branch-a" {
		t.Fatalf("expected true branch, got %#v", ne.Outputs)
	}
	if _, hasFalse := ne.Outputs["false"]; hasFalse {
		t.Fatalf("false branch should be empty, got %#v", ne.Outputs["false"])
	}
}
