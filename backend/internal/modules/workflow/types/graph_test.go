package types

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestTopoSort(t *testing.T) {
	order, err := TopoSort(
		[]Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		[]Edge{{Source: "a", Target: "b"}, {Source: "b", Target: "c"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "a,b,c" {
		t.Fatalf("order=%v", order)
	}

	if _, err := TopoSort(
		[]Node{{ID: "a"}, {ID: "b"}},
		[]Edge{{Source: "a", Target: "b"}, {Source: "b", Target: "a"}},
	); err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestScheduleExpression(t *testing.T) {
	nodes := []Node{{
		Type:   "receive-scheduled-trigger",
		Inputs: []Parameter{{Name: "scheduleExpression", Value: "0 8 * * *"}},
	}}
	if got := ScheduleExpression(nodes); got != "0 8 * * *" {
		t.Fatalf("got %q", got)
	}
	if got := FirstInputString(nodes, "other", "scheduleExpression"); got != "" {
		t.Fatalf("wrong type = %q", got)
	}
}

// Annotations are saved with the graph but are not part of what runs.
func TestExecutableGraphLeavesOutAnnotations(t *testing.T) {
	graphNodes := []Node{
		{ID: "note", Type: "sticky-note"}, {ID: "a", Type: "fetch"}, {ID: "frame", Type: "group"},
		{ID: "b", Type: "fetch"}, {ID: "arrow", Type: "shape"}, {ID: "memo", Type: "note"},
	}
	edges := []Edge{
		{Source: "a", Target: "b"},
		{Source: "note", Target: "b"},
		{Source: "a", Target: "frame"},
		{Source: "a", Target: "ghost"},
	}
	steps, wires := ExecutableGraph(graphNodes, edges)
	if len(steps) != 2 || steps[0].ID != "a" || steps[1].ID != "b" {
		t.Fatalf("steps = %+v", steps)
	}
	if !reflect.DeepEqual(wires, []Edge{{Source: "a", Target: "b"}}) {
		t.Fatalf("wires = %+v", wires)
	}

	order, err := TopoSort(graphNodes, edges)
	if err != nil || strings.Join(order, ",") != "a,b" {
		t.Fatalf("order = %v, %v", order, err)
	}
	// A cycle that only exists through an annotation is not a cycle.
	if _, err := TopoSort(graphNodes, append(edges, Edge{Source: "b", Target: "note"}, Edge{Source: "note", Target: "a"})); err != nil {
		t.Fatalf("edges through an annotation must be ignored: %v", err)
	}
	for _, nodeType := range []string{"sticky-note", "group", "shape", "note"} {
		if !IsVisualNode(nodeType) {
			t.Fatalf("%s is an annotation", nodeType)
		}
	}
	if IsVisualNode("fetch") || IsVisualNode("") {
		t.Fatal("a step is not an annotation")
	}
}

// An opaque value is stored as the payload it wraps.
func TestOpaqueMarshalsAsItsValue(t *testing.T) {
	node := Node{ID: "in", Type: "logic-input", Inputs: []Parameter{{Name: "payload", Value: Opaque{Value: map[string]any{"note": "{{ x }}"}}}}}
	got, err := json.Marshal(node.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `[{"name":"payload","type":"","value":{"note":"{{ x }}"}}]` {
		t.Fatalf("got %s", got)
	}
}

func TestEdgeKey(t *testing.T) {
	if got := EdgeKey(Edge{ID: "e7", Source: "a", Target: "b"}); got != "e7" {
		t.Fatalf("got %q", got)
	}
	if got := EdgeKey(Edge{Source: "a", Target: "b"}); got != "a:out->b:in" {
		t.Fatalf("got %q", got)
	}
	if got := EdgeKey(Edge{Source: "a", Target: "b", SourceOutput: "true", TargetInput: "value"}); got != "a:true->b:value" {
		t.Fatalf("got %q", got)
	}
}

func TestGraphTrigger_IsWhatTheTriggerNodeDoes(t *testing.T) {
	node := func(nodeType string, inputs ...Parameter) Node {
		return Node{ID: nodeType, Type: nodeType, Inputs: inputs}
	}
	in := func(name, value string) Parameter { return Parameter{Name: name, Type: "string", Value: value} }
	cases := []struct {
		name  string
		nodes []Node
		want  string
		ok    bool
	}{
		{"an ERP event names the event", []Node{node("notify"), node("receive-erp-event", in("eventName", " customer.created "))}, "customer.created", true},
		{"an ERP event without an event yet", []Node{node("receive-erp-event")}, TriggerManual, true},
		{"a schedule", []Node{node("receive-scheduled-trigger", in("scheduleExpression", "0 9 * * *"))}, TriggerScheduled, true},
		{"the designer's manual trigger", []Node{node("receive-scheduled-trigger", in("scheduleExpression", ManualScheduleExpression))}, TriggerManual, true},
		{"a schedule node without a schedule", []Node{node("receive-scheduled-trigger")}, TriggerManual, true},
		{"a webhook", []Node{node("http-webhook")}, TriggerHTTPHook, true},
		{"no trigger node keeps the stored trigger", []Node{node("notify")}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := GraphTrigger(tc.nodes)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("GraphTrigger = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// StepsVersion changes with the steps and their links, and with nothing else:
// not where a step sits on the canvas, nor its presentation data. A run's
// stored definition, read back from JSON, has the StepsVersion of the
// workflow it ran.
func TestStepsVersion_IsTheStepsOnly(t *testing.T) {
	nodes := []Node{
		{ID: "t", Type: "receive-erp-event", Inputs: []Parameter{{Name: "eventName", Type: "string", Value: "customer.created"}}},
		{ID: "n", Name: "Notify", Type: "erp-send-notification", Inputs: []Parameter{{Name: "limit", Type: "number", Value: 3.0}}},
	}
	edges := []Edge{{ID: "e1", Source: "t", Target: "n", SourceOutput: "entity", TargetInput: "record"}}
	base := StepsVersion(nodes, edges)
	if len(base) != 64 {
		t.Fatalf("StepsVersion = %q, want a sha256 hex", base)
	}

	moved := append([]Node(nil), nodes...)
	moved[1].Position = Position{X: 400, Y: 120}
	moved[1].Data = map[string]any{"color": "blue", "note": "follow up"}
	if got := StepsVersion(moved, edges); got != base {
		t.Fatal("moving a step or changing its presentation changed StepsVersion")
	}

	stored, err := json.Marshal(WorkflowGraph{Nodes: nodes, Edges: edges, Tags: []string{"crm"}, Status: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	var readBack WorkflowGraph
	if err := json.Unmarshal(stored, &readBack); err != nil {
		t.Fatal(err)
	}
	if got := StepsVersion(readBack.Nodes, readBack.Edges); got != base {
		t.Fatal("a definition read back from JSON has another StepsVersion")
	}

	edited := append([]Node(nil), nodes...)
	edited[1].Inputs = []Parameter{{Name: "limit", Type: "number", Value: 4.0}}
	relinked := []Edge{{ID: "e1", Source: "t", Target: "n", SourceOutput: "entity", TargetInput: "other"}}
	for name, got := range map[string]string{
		"an edited step input": StepsVersion(edited, edges),
		"a changed link":       StepsVersion(nodes, relinked),
		"a removed step":       StepsVersion(nodes[:1], nil),
	} {
		if got == base {
			t.Errorf("%s left StepsVersion unchanged", name)
		}
	}
	if StepsVersion(nodes, nil) != StepsVersion(nodes, []Edge{}) {
		t.Error("no links and an empty list of links differ")
	}
}
