package types

import (
	"encoding/json"
	"reflect"
	"testing"
)

func sampleWorkflow() *Workflow {
	return &Workflow{
		Nodes:  []Node{{ID: "n1", Type: "receive-erp-event"}},
		Edges:  []Edge{{Source: "n1", Target: "n2"}},
		Tags:   []string{"entity:SalesOrder"},
		Status: "draft",
		View: map[string]any{
			"viewport": map[string]any{"x": 12.5, "y": -40.0, "zoom": 0.8},
			"layout":   map[string]any{"direction": "LR", "snapToGrid": true},
		},
		UpdatedBy: "user-b",
	}
}

// The canvas view is stored with the document and comes back exactly as it
// was sent, but it is presentation state: the definition (what runs, what the
// definition hash covers, what a revision snapshots) must not contain it.
func TestWorkflowDocument_RoundTripsTheViewOutsideTheDefinition(t *testing.T) {
	wf := sampleWorkflow()

	stored, err := json.Marshal(wf.Document())
	if err != nil {
		t.Fatalf("marshal document: %v", err)
	}
	var loaded WorkflowGraph
	if err := json.Unmarshal(stored, &loaded); err != nil {
		t.Fatalf("unmarshal document: %v", err)
	}
	var reopened Workflow
	reopened.ApplyGraph(loaded)

	if !reflect.DeepEqual(reopened.View, wf.View) {
		t.Fatalf("view after a save/load = %v, want %v", reopened.View, wf.View)
	}
	if reopened.UpdatedBy != "user-b" {
		t.Fatalf("updatedBy after a save/load = %q, want user-b", reopened.UpdatedBy)
	}

	definition := wf.Graph()
	if definition.View != nil || definition.UpdatedBy != "" {
		t.Fatalf("definition carries document state: view=%v updatedBy=%q", definition.View, definition.UpdatedBy)
	}
}

func TestWorkflowGraph_IsUnchangedByViewAndEditor(t *testing.T) {
	before, err := json.Marshal(sampleWorkflow().Graph())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	moved := sampleWorkflow()
	moved.View = map[string]any{"viewport": map[string]any{"x": 900.0, "y": 900.0, "zoom": 2.0}}
	moved.UpdatedBy = "someone-else"
	after, err := json.Marshal(moved.Graph())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("panning the canvas changed the definition:\n%s\n%s", before, after)
	}
}

func TestApplyGraph_KeepsViewWhenTheGraphHasNone(t *testing.T) {
	wf := sampleWorkflow()
	wf.ApplyGraph(WorkflowGraph{Nodes: []Node{{ID: "n9"}}})
	if wf.View == nil || wf.UpdatedBy != "user-b" {
		t.Fatalf("applying a graph without document state dropped it: view=%v updatedBy=%q", wf.View, wf.UpdatedBy)
	}
}

func TestWorkflowTemplateGraph_CarriesTheView(t *testing.T) {
	tpl := WorkflowTemplate{Nodes: []Node{{ID: "n1"}}, View: map[string]any{"viewport": map[string]any{"zoom": 1.5}}}
	if !reflect.DeepEqual(tpl.Graph().View, tpl.View) {
		t.Fatalf("template graph view = %v, want %v", tpl.Graph().View, tpl.View)
	}
}
