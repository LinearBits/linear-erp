package execution

import (
	"context"
	"maps"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// echoNode returns a copy of its inputs as its outputs.
type echoNode struct{}

func (echoNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: maps.Clone(nc.Inputs)}, nil
}

// constNode returns fixed outputs.
type constNode struct{ outputs map[string]any }

func (n constNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	return nodes.NodeResult{Outputs: n.outputs}, nil
}

// blockingNode waits until its context ends and reports why.
type blockingNode struct {
	started chan struct{}
}

func (n blockingNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	if n.started != nil {
		close(n.started)
	}
	<-nc.Ctx.Done()
	return nodes.NodeResult{}, nc.Ctx.Err()
}

// testRegistry registers each node under its map key as the type id.
func testRegistry(types map[string]nodes.ExecutableNode) *nodes.Registry {
	reg := nodes.NewRegistry()
	for id, node := range types {
		reg.MustRegister(nodes.NodeType{ID: id, Type: id}, func() nodes.ExecutableNode { return node })
	}
	return reg
}

func mustExecute(t *testing.T, e *Executor, ctx context.Context, wf *wftypes.Workflow) (*wftypes.WorkflowExecution, map[string]wftypes.NodeExecution) {
	t.Helper()
	exec, err := e.Execute(ctx, wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	byID := make(map[string]wftypes.NodeExecution, len(exec.NodeExecutions))
	for _, ne := range exec.NodeExecutions {
		if _, dup := byID[ne.NodeID]; dup {
			t.Fatalf("node %q recorded twice", ne.NodeID)
		}
		byID[ne.NodeID] = ne
	}
	return exec, byID
}

func input(name string, value any) wftypes.Parameter {
	return wftypes.Parameter{Name: name, Value: value}
}
