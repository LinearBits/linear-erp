package workflow

import (
	"sync"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

var registerEdgeTestNodes = sync.OnceFunc(func() {
	// Register some built-in nodes with known port types
	nodes.MustRegister(nodes.NodeType{
		ID:       "source-node-type",
		Type:     "source-node-type",
		Category: nodes.CategoryLogic,
		Outputs: []nodes.Parameter{
			{Name: "num_out", Type: "number"},
			{Name: "str_out", Type: "string"},
			{Name: "json_out", Type: "json"},
			{Name: "any_out", Type: "any"},
		},
	}, func() nodes.ExecutableNode { return nil })

	nodes.MustRegister(nodes.NodeType{
		ID:       "target-node-type",
		Type:     "target-node-type",
		Category: nodes.CategoryLogic,
		Inputs: []nodes.Parameter{
			{Name: "num_in", Type: "number"},
			{Name: "str_in", Type: "string"},
			{Name: "json_in", Type: "json"},
			{Name: "any_in", Type: "any"},
		},
	}, func() nodes.ExecutableNode { return nil })
})

func TestValidateWorkflowEdges(t *testing.T) {
	svc := newUnitService()

	registerEdgeTestNodes()

	tests := []struct {
		name      string
		nodesList []wftypes.Node
		edgeList  []wftypes.Edge
		expectErr bool
	}{
		{
			name: "compatible number output to number input",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "num_out", TargetInput: "num_in"},
			},
			expectErr: false,
		},
		{
			name: "compatible any output to number input",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "any_out", TargetInput: "num_in"},
			},
			expectErr: false,
		},
		{
			name: "compatible number output to string input (coercible)",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "num_out", TargetInput: "str_in"},
			},
			expectErr: false,
		},
		{
			name: "compatible json output to number input",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "json_out", TargetInput: "num_in"},
			},
			expectErr: false,
		},
		{
			name: "incompatible number output to json input (json is compatible)",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "num_out", TargetInput: "json_in"},
			},
			expectErr: false,
		},
		{
			name: "incompatible string output to number input",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "str_out", TargetInput: "num_in"},
			},
			expectErr: true,
		},
		{
			name: "nonexistent source node",
			nodesList: []wftypes.Node{
				{ID: "n2", Type: "target-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "num_out", TargetInput: "num_in"},
			},
			expectErr: true,
		},
		{
			name: "nonexistent target node",
			nodesList: []wftypes.Node{
				{ID: "n1", Type: "source-node-type"},
			},
			edgeList: []wftypes.Edge{
				{Source: "n1", Target: "n2", SourceOutput: "num_out", TargetInput: "num_in"},
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.workflowSvc().ValidateWorkflowEdges(unitCompanyCtx(), tt.nodesList, tt.edgeList)
			if (err != nil) != tt.expectErr {
				t.Errorf("validateWorkflowEdges() error = %v, expectErr = %v", err, tt.expectErr)
			}
		})
	}
}
