package execution

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestMergePinnedUpstreamOutputs_pinsOnly(t *testing.T) {
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{
			{
				ID: "upstream",
				Metadata: map[string]string{
					"pinnedData": `[{"json":{"id":1}}]`,
				},
			},
			{ID: "target"},
		},
		Edges: []wftypes.Edge{{Source: "upstream", Target: "target"}},
	}
	out, err := mergePinnedUpstreamOutputs(wf, "target", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out["upstream"]["id"] != float64(1) {
		t.Fatalf("expected hoisted id=1, got %#v", out["upstream"])
	}
}

func TestRunNode_usePin(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "double", Type: "double"}, func() nodes.ExecutableNode { return doubleNode{} })
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{
			{
				ID:   "upstream",
				Type: "double",
				Metadata: map[string]string{
					"pinnedData": `[{"value":5}]`,
				},
			},
			{
				ID:     "n1",
				Type:   "double",
				Inputs: []wftypes.Parameter{{Name: "value", Value: float64(5)}},
			},
		},
		Edges: []wftypes.Edge{{Source: "upstream", Target: "n1"}},
	}
	ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
		NodeID: "n1",
		UsePin: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ne.Outputs["value"] != float64(10) {
		t.Fatalf("got %v", ne.Outputs["value"])
	}
}

func TestRunNode_usePin_clientUpstreamOnly(t *testing.T) {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "double", Type: "double"}, func() nodes.ExecutableNode { return doubleNode{} })
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{
			{ID: "upstream", Type: "double"},
			{
				ID:     "n1",
				Type:   "double",
				Inputs: []wftypes.Parameter{{Name: "value", Value: float64(5)}},
			},
		},
		Edges: []wftypes.Edge{{Source: "upstream", Target: "n1"}},
	}
	ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
		NodeID: "n1",
		UsePin: true,
		UpstreamOutputs: map[string]map[string]any{
			"upstream": {"value": float64(5)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ne.Outputs["value"] != float64(10) {
		t.Fatalf("got %v", ne.Outputs["value"])
	}
}

func TestRunNode_usePin_missingPin(t *testing.T) {
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{{ID: "upstream"}, {ID: "target"}},
		Edges: []wftypes.Edge{{Source: "upstream", Target: "target"}},
	}
	_, err := mergePinnedUpstreamOutputs(wf, "target", nil)
	if err == nil {
		t.Fatal("expected error for missing pin")
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 400 {
		t.Fatalf("expected bad request, got %T: %v", err, err)
	}
}

func TestMergePinnedUpstreamOutputs_clientComplete(t *testing.T) {
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{{ID: "upstream"}, {ID: "target"}},
		Edges: []wftypes.Edge{{Source: "upstream", Target: "target"}},
	}
	client := map[string]map[string]any{
		"upstream": {"count": float64(3)},
	}
	out, err := mergePinnedUpstreamOutputs(wf, "target", client)
	if err != nil {
		t.Fatal(err)
	}
	if out["upstream"]["count"] != float64(3) {
		t.Fatalf("got %#v", out)
	}
}

// A step is tested with the live result of one upstream node and the pinned
// data of another: the supplied result needs no pin of its own.
func TestMergePinnedUpstreamOutputs_clientAndPins(t *testing.T) {
	wf := &wftypes.Workflow{
		Nodes: []wftypes.Node{
			{ID: "live"},
			{ID: "pinned", Metadata: map[string]string{"pinnedData": `[{"json":{"id":1}}]`}},
			{ID: "target"},
		},
		Edges: []wftypes.Edge{{Source: "live", Target: "target"}, {Source: "pinned", Target: "target"}},
	}
	out, err := mergePinnedUpstreamOutputs(wf, "target", map[string]map[string]any{
		"live": {"count": float64(3)},
	})
	if err != nil {
		t.Fatalf("the supplied result and the pin together cover both upstream nodes: %v", err)
	}
	if out["live"]["count"] != float64(3) || out["pinned"]["id"] != float64(1) {
		t.Fatalf("got %#v", out)
	}

	wf.Nodes[1].Metadata = nil
	if _, err := mergePinnedUpstreamOutputs(wf, "target", map[string]map[string]any{"live": {"count": float64(3)}}); err == nil ||
		!strings.Contains(err.Error(), "[pinned]") {
		t.Fatalf("the error must name the node that has neither a result nor a pin, got %v", err)
	}
}
