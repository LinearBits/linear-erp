package execution

// GAP-112: continueOnError partial failure — a downstream node that declares
// continueOnError=true must still execute when its upstream failed, and the
// final execution record must contain partial results for the downstream node.

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type errorNode struct{}

func (errorNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Error: "upstream-fail"}, nil
}

type partialErrorNode struct{}

func (partialErrorNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Error: "partial-fail", Outputs: map[string]any{
		"items": []any{map[string]any{"id": "kept"}}, "summary": "kept",
	}}, nil
}

type downstreamNode struct{}

func (downstreamNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: map[string]any{"ran": true}}, nil
}

// TestContinueOnError_PartialFailure verifies that a downstream node with
// continueOnError=true runs even when its upstream edge source failed, and
// that partial results are present in the final execution record.
func TestContinueOnError_PartialFailure(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "fail", Type: "fail"}, func() nodes.ExecutableNode { return errorNode{} })
	reg.MustRegister(nodes.NodeType{ID: "down", Type: "down"}, func() nodes.ExecutableNode { return downstreamNode{} })

	wf := &wftypes.Workflow{
		ID: "wf-coe",
		Nodes: []wftypes.Node{
			{ID: "n1", Type: "fail"},
			{
				ID:       "n2",
				Type:     "down",
				Metadata: map[string]string{"continueOnError": "true"},
			},
		},
		Edges: []wftypes.Edge{
			{Source: "n1", SourceOutput: "output", Target: "n2", TargetInput: "input"},
		},
	}

	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute returned go error: %v", err)
	}

	// Overall workflow is error because n1 failed, but n2 must have run.
	if exec.Status != wftypes.StatusError {
		t.Fatalf("expected StatusError overall (n1 failed), got %s", exec.Status)
	}

	var n1, n2 *wftypes.NodeExecution
	for i := range exec.NodeExecutions {
		switch exec.NodeExecutions[i].NodeID {
		case "n1":
			n1 = &exec.NodeExecutions[i]
		case "n2":
			n2 = &exec.NodeExecutions[i]
		}
	}
	if n1 == nil || n1.Status != wftypes.StatusError {
		t.Fatalf("n1 not in error state: %+v", n1)
	}
	if n2 == nil {
		t.Fatal("n2 (continueOnError node) did not execute")
	}
	if n2.Status == wftypes.StatusSkipped {
		t.Fatal("n2 was skipped; continueOnError should allow it to run despite upstream failure")
	}
	if n2.Outputs == nil || n2.Outputs["ran"] != true {
		t.Fatalf("n2 did not produce expected output: %+v", n2.Outputs)
	}
}

func TestContinueOnError_ExpressionReadsPartialOutput(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "partial", Type: "partial"}, func() nodes.ExecutableNode { return partialErrorNode{} })
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })
	wf := &wftypes.Workflow{
		ID: "wf-partial-expression",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "partial"},
			{ID: "target", Type: "pass", Metadata: map[string]string{"continueOnError": "true"},
				Inputs: []wftypes.Parameter{{Name: "in", Value: "{{ json.summary }}"}}},
		},
		Edges: []wftypes.Edge{{Source: "source", Target: "target"}},
	}
	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil || exec == nil || len(exec.NodeExecutions) != 2 {
		t.Fatalf("workflow did not run recovery node: execution=%+v err=%v", exec, err)
	}
	if got := exec.NodeExecutions[1].Outputs["out"]; got != "kept" {
		t.Fatalf("recovery expression lost partial output: %v", got)
	}
}
