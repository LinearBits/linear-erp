package workflowsvc

import (
	"slices"
	"testing"
)

func TestLayoutAndPorts(t *testing.T) {
	if !areBackendPortTypesCompatible("json", "number") {
		t.Fatal("json should be compatible")
	}
	if areBackendPortTypesCompatible("number", "boolean") {
		t.Fatal("number/boolean should not match")
	}
	dir, nodeSep, rankSep := resolveLayoutSpacing(LayoutEvaluateRequest{})
	if dir != "LR" || nodeSep != 80 || rankSep != 150 {
		t.Fatalf("defaults = %s %v %v", dir, nodeSep, rankSep)
	}
}

// The nodes of one layer keep the order of the request, so the same graph is
// always laid out the same way. They used to be read from a map and swapped
// places from one call to the next.
func TestEvaluateLayout_SameRequestSameLayout(t *testing.T) {
	req := LayoutEvaluateRequest{
		Nodes: []LayoutEvaluateNode{{ID: "trigger"}, {ID: "b"}, {ID: "a"}, {ID: "d"}, {ID: "c"}},
		Edges: []LayoutEvaluateEdge{
			{Source: "trigger", Target: "a"}, {Source: "trigger", Target: "b"},
			{Source: "trigger", Target: "c"}, {Source: "trigger", Target: "d"},
		},
	}
	svc := New(Config{})
	first, err := svc.EvaluateLayout(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	order := make([]string, len(first.Nodes))
	for i, n := range first.Nodes {
		order[i] = n.ID
	}
	if !slices.Equal(order, []string{"trigger", "b", "a", "d", "c"}) {
		t.Fatalf("layout order = %v, want the request order", order)
	}
	for run := 0; run < 50; run++ {
		again, err := svc.EvaluateLayout(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(again.Nodes, first.Nodes) {
			t.Fatalf("run %d laid the graph out differently:\n%+v\nfirst run:\n%+v", run, again.Nodes, first.Nodes)
		}
	}
}
