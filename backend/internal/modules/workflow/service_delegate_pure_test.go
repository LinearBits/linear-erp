package workflow

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestCloneViaJSON_RoundTrip(t *testing.T) {
	type src struct {
		Name string `json:"name"`
		N    int    `json:"n"`
	}
	type dst struct {
		Name string `json:"name"`
		N    int    `json:"n"`
	}
	out, err := cloneViaJSON[src, dst](src{Name: "flow", N: 3})
	if err != nil || out.Name != "flow" || out.N != 3 {
		t.Fatalf("cloneViaJSON: out=%+v err=%v", out, err)
	}
}

func TestCloneSliceViaJSON_EmptyNil(t *testing.T) {
	out, err := cloneSliceViaJSON[string, string](nil)
	if err != nil || out != nil {
		t.Fatalf("got %#v err=%v", out, err)
	}
}

func TestClonePtrViaJSON_Nil(t *testing.T) {
	out, err := clonePtrViaJSON[string, string](nil)
	if err != nil || out != nil {
		t.Fatalf("got %#v err=%v", out, err)
	}
}

func TestOrEmptyNodesAndEdges(t *testing.T) {
	if nodes := orEmptyNodes(nil); len(nodes) != 0 {
		t.Fatalf("nil nodes should be nil or empty, got %#v", nodes)
	}
	if len(orEmptyNodes([]wftypes.Node{{ID: "n1"}})) != 1 {
		t.Fatal("non-empty nodes preserved")
	}
	if edges := orEmptyEdges(nil); len(edges) != 0 {
		t.Fatalf("nil edges should be nil or empty, got %#v", edges)
	}
}

func TestNormalizeWorkflowTags_Delegates(t *testing.T) {
	tags := normalizeWorkflowTags([]string{"  sales ", "sales", ""})
	if len(tags) == 0 {
		t.Fatalf("expected normalized tags, got %#v", tags)
	}
}

// The handlers describe a workflow for its reader through the service they
// are given: every wrapper the routes are wired with must pass that on.
func TestHandlerServicesDescribeWorkflowsForTheirCaller(t *testing.T) {
	var _ wftypes.CallerDescriber = (*coreServiceBridge)(nil)
	var _ wftypes.CallerDescriber = canvasServiceAdapter{}
	var _ wftypes.CallerDescriber = (*Service)(nil)
}
