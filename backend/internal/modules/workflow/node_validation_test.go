package workflow

import (
	"sync"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

var registerNodeValidationFixture = sync.OnceFunc(func() {
	// Register a dummy node in nodes.Default to act as a built-in node
	dummyType := nodes.NodeType{
		ID:       "my-builtin-node",
		Type:     "my-builtin-node",
		Category: nodes.CategoryLogic,
	}
	nodes.MustRegister(dummyType, func() nodes.ExecutableNode { return nil })
})

func TestValidateWorkflowNodes(t *testing.T) {
	// Create a service
	svc := newUnitService()

	registerNodeValidationFixture()

	tests := []struct {
		name      string
		nodesList []wftypes.Node
		expectErr bool
	}{
		{
			name: "valid built-in node",
			nodesList: []wftypes.Node{
				{ID: "node-1", Type: "my-builtin-node"},
			},
			expectErr: false,
		},
		{
			// WF-017: broad prefix allowlist removed; unregistered ai:/integration: types are now rejected.
			name: "invalid unregistered predefined-prefix node",
			nodesList: []wftypes.Node{
				{ID: "node-3", Type: "ai:ai.openai"},
				{ID: "node-4", Type: "integration:slack"},
			},
			expectErr: true,
		},
		{
			name: "invalid nonexistent node type",
			nodesList: []wftypes.Node{
				{ID: "node-5", Type: "completely-nonexistent-node-type"},
			},
			expectErr: true,
		},
		{
			// Tenant plugin nodes are gone: a custom: type is an unknown type.
			name: "invalid custom plugin node",
			nodesList: []wftypes.Node{
				{ID: "node-6", Type: "custom:any-plugin"},
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.workflowSvc().ValidateWorkflowNodes(unitCompanyCtx(), tt.nodesList)
			if (err != nil) != tt.expectErr {
				t.Errorf("ValidateWorkflowNodes() error = %v, expectErr = %v", err, tt.expectErr)
			}
		})
	}
}
