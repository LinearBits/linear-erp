package execution

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type panicNode struct{}

func (panicNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	panic("boom")
}

// A panicking node must fail only that node and the run must still produce a
// persisted execution record (StatusError) rather than unwinding the goroutine.
func TestExecutorNodePanicIsContained(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "boom", Type: "boom"}, func() nodes.ExecutableNode { return panicNode{} })

	wf := &wftypes.Workflow{
		ID:    "wf-panic",
		Nodes: []wftypes.Node{{ID: "a", Type: "boom"}},
	}

	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute returned go error: %v", err)
	}
	if exec == nil {
		t.Fatal("execution record is nil")
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error", exec.Status)
	}
	if len(exec.NodeExecutions) != 1 {
		t.Fatalf("got %d node execs, want 1", len(exec.NodeExecutions))
	}
	ne := exec.NodeExecutions[0]
	if ne.Status != wftypes.StatusError {
		t.Fatalf("node status = %s, want error", ne.Status)
	}
	if !strings.Contains(ne.Error, "panicked") {
		t.Fatalf("node error = %q, want it to mention panic", ne.Error)
	}
}

// Exceeding maxNodesPerRun must abort the run with StatusError and the cap message.
func TestExecutorMaxNodesPerRun(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })

	total := maxNodesPerRun + 5
	wf := &wftypes.Workflow{ID: "wf-cap"}
	for i := 0; i < total; i++ {
		wf.Nodes = append(wf.Nodes, wftypes.Node{ID: fmt.Sprintf("n%d", i), Type: "pass"})
	}

	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error", exec.Status)
	}
	if !strings.Contains(exec.Error, "maximum") {
		t.Fatalf("error = %q, want it to mention the node cap", exec.Error)
	}
}

// A pre-cancelled context must yield StatusCancelled without running a node;
// the nodes the run never reached are recorded as skipped, with the reason.
func TestExecutorContextCancelled(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "pass", Type: "pass"}, func() nodes.ExecutableNode { return passNode{} })

	wf := &wftypes.Workflow{
		ID: "wf-cancel",
		Nodes: []wftypes.Node{
			{ID: "a", Type: "pass"},
			{ID: "b", Type: "pass"},
		},
		Edges: []wftypes.Edge{{Source: "a", Target: "b", SourceOutput: "out", TargetInput: "in"}},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	exec, err := NewExecutor(reg, nil).Execute(ctx, wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCancelled || exec.Error != "" {
		t.Fatalf("status = %s error=%q, want cancelled with no error", exec.Status, exec.Error)
	}
	if len(exec.NodeExecutions) != 2 {
		t.Fatalf("got %d node execs, want one entry per unreached node", len(exec.NodeExecutions))
	}
	for _, ne := range exec.NodeExecutions {
		if ne.Status != wftypes.StatusSkipped || ne.SkipReason != wftypes.SkipRunCancelled || ne.StartedAt != nil {
			t.Fatalf("node %s = %+v, want skipped (run cancelled) and never started", ne.NodeID, ne)
		}
	}
}

// A node declaring a required input that is not supplied must fail with the
// missing-input error.
func TestExecutorRequiredInputMissing(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(
		nodes.NodeType{
			ID:     "needs",
			Type:   "needs",
			Inputs: []nodes.Parameter{{Name: "must", Required: true}},
		},
		func() nodes.ExecutableNode { return passNode{} },
	)

	wf := &wftypes.Workflow{
		ID:    "wf-required",
		Nodes: []wftypes.Node{{ID: "a", Type: "needs"}},
	}

	exec, err := NewExecutor(reg, nil).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error", exec.Status)
	}
	if len(exec.NodeExecutions) != 1 {
		t.Fatalf("got %d node execs, want 1", len(exec.NodeExecutions))
	}
	if got := exec.NodeExecutions[0].Error; !strings.Contains(got, "required input") || !strings.Contains(got, "missing") {
		t.Fatalf("node error = %q, want required-input-missing", got)
	}
}
