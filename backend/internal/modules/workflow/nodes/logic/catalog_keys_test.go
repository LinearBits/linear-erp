package logic_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestValidateWorkflowNodes_acceptsCatalogKeys(t *testing.T) {
	t.Setenv("WORKFLOW_UPLOADS_DIR", t.TempDir())
	svc := &workflowsvc.Service{}
	catalogKeys := []string{
		"logic:conditional-fork",
		"logic:switch-fork",
		"logic:conditional-join",
		"logic:switch-join",
	}
	for _, nodeType := range catalogKeys {
		if _, ok := nodes.Default.Lookup(nodeType); !ok {
			t.Fatalf("expected %q in node registry", nodeType)
		}
		if _, ok := nodes.Default.Create(nodeType); !ok {
			t.Fatalf("expected %q to create a node", nodeType)
		}
	}
	nodeList := make([]wftypes.Node, len(catalogKeys))
	for i, nodeType := range catalogKeys {
		nodeList[i] = wftypes.Node{ID: "n-" + nodeType, Type: nodeType}
	}
	t.Setenv("WORKFLOW_UPLOADS_DIR", t.TempDir())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString()})
	if err := svc.ValidateWorkflowNodes(ctx, nodeList); err != nil {
		t.Fatalf("ValidateWorkflowNodes catalog keys: %v", err)
	}
}

// A catalog key is a second id of a node, not a second node: the palette must
// list each branching node once.
func TestCatalogKeysAreNotListedAsSeparateNodes(t *testing.T) {
	catalogKeys := map[string]string{
		"logic:conditional-fork": "conditional-fork",
		"logic:switch-fork":      "switch-fork",
		"logic:conditional-join": "conditional-join",
		"logic:switch-join":      "switch-join",
	}
	for _, nodeType := range nodes.Default.Types() {
		if _, isCatalogKey := catalogKeys[nodeType.ID]; isCatalogKey {
			t.Fatalf("%q is listed as its own node type", nodeType.ID)
		}
	}
	for key, id := range catalogKeys {
		resolved, ok := nodes.Default.Lookup(key)
		if !ok || resolved.ID != id {
			t.Fatalf("%q resolves to %q, want %q", key, resolved.ID, id)
		}
	}
}
