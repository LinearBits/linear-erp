package workflow

import (
	"context"
	"testing"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func TestEvaluateLayout_Empty(t *testing.T) {
	s := newUnitService()
	req := workflowsvc.LayoutEvaluateRequest{
		Nodes: []workflowsvc.LayoutEvaluateNode{},
		Edges: []workflowsvc.LayoutEvaluateEdge{},
	}
	res, err := s.EvaluateLayout(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Nodes) != 0 {
		t.Errorf("expected 0 nodes, got %d", len(res.Nodes))
	}
}

func TestEvaluateLayout_SequenceHorizontal(t *testing.T) {
	s := newUnitService()
	req := workflowsvc.LayoutEvaluateRequest{
		Nodes: []workflowsvc.LayoutEvaluateNode{
			{ID: "node-c", Width: 200, Height: 80},
			{ID: "node-a", Width: 200, Height: 80},
			{ID: "node-b", Width: 200, Height: 80},
		},
		Edges: []workflowsvc.LayoutEvaluateEdge{
			{Source: "node-a", Target: "node-b"},
			{Source: "node-b", Target: "node-c"},
		},
		Direction: "LR",
		NodeSep:   80,
		RankSep:   150,
	}

	res, err := s.EvaluateLayout(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(res.Nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(res.Nodes))
	}

	// Map results for verification
	posMap := make(map[string]workflowsvc.LayoutPosition)
	for _, n := range res.Nodes {
		posMap[n.ID] = n.Position
	}

	posA, okA := posMap["node-a"]
	posB, okB := posMap["node-b"]
	posC, okC := posMap["node-c"]

	if !okA || !okB || !okC {
		t.Fatalf("missing nodes in layout response")
	}

	// Verify horizontal ordering A -> B -> C
	if !(posA.X < posB.X) {
		t.Errorf("expected A.X < B.X, got %f vs %f", posA.X, posB.X)
	}
	if !(posB.X < posC.X) {
		t.Errorf("expected B.X < C.X, got %f vs %f", posB.X, posC.X)
	}

	// Because it's a simple path and centered, Y coordinates should be identical or very close (e.g. centering offset)
	if posA.Y != posB.Y || posB.Y != posC.Y {
		t.Errorf("expected centered Y coordinates to be identical, got A.Y=%f, B.Y=%f, C.Y=%f", posA.Y, posB.Y, posC.Y)
	}
}

func TestEvaluateLayout_SequenceVertical(t *testing.T) {
	s := newUnitService()
	req := workflowsvc.LayoutEvaluateRequest{
		Nodes: []workflowsvc.LayoutEvaluateNode{
			{ID: "node-a", Width: 100, Height: 100},
			{ID: "node-b", Width: 100, Height: 100},
		},
		Edges: []workflowsvc.LayoutEvaluateEdge{
			{Source: "node-a", Target: "node-b"},
		},
		Direction: "TB",
		NodeSep:   80,
		RankSep:   100,
	}

	res, err := s.EvaluateLayout(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	posMap := make(map[string]workflowsvc.LayoutPosition)
	for _, n := range res.Nodes {
		posMap[n.ID] = n.Position
	}

	posA := posMap["node-a"]
	posB := posMap["node-b"]

	// Verify vertical ordering A -> B
	if !(posA.Y < posB.Y) {
		t.Errorf("expected A.Y < B.Y in TB layout, got %f vs %f", posA.Y, posB.Y)
	}
	if posA.X != posB.X {
		t.Errorf("expected centered X coordinates to be identical in TB layout, got A.X=%f, B.X=%f", posA.X, posB.X)
	}
}

func TestEvaluateLayout_Cycle(t *testing.T) {
	s := newUnitService()
	req := workflowsvc.LayoutEvaluateRequest{
		Nodes: []workflowsvc.LayoutEvaluateNode{
			{ID: "node-a", Width: 100, Height: 100},
			{ID: "node-b", Width: 100, Height: 100},
		},
		Edges: []workflowsvc.LayoutEvaluateEdge{
			{Source: "node-a", Target: "node-b"},
			{Source: "node-b", Target: "node-a"},
		},
		Direction: "LR",
	}

	// Verify the layout algorithm handles cycles gracefully without hanging
	res, err := s.EvaluateLayout(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(res.Nodes) != 2 {
		t.Errorf("expected 2 nodes, got %d", len(res.Nodes))
	}
}
