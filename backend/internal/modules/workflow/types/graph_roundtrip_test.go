package types

import (
	"encoding/json"
	"testing"
)

// The canvas saves editor-only fields (node data, edge id/label) with the
// graph; they must survive a save/load so a workflow reopens as designed.
func TestWorkflowGraphKeepsCanvasPresentationFields(t *testing.T) {
	in := []byte(`{
		"nodes": [{
			"id": "trigger_1", "name": "", "type": "receive-erp-event",
			"position": {"x": 280, "y": 80},
			"inputs": [{"name": "eventName", "value": "sale.created"}],
			"data": {"title": "When a sale is created", "event": "sale.created", "color": "#10b981"}
		}],
		"edges": [{
			"id": "e1", "source": "trigger_1", "target": "cond_1",
			"sourceOutput": "true", "targetInput": "", "label": "Yes"
		}]
	}`)

	var graph WorkflowGraph
	if err := json.Unmarshal(in, &graph); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out, err := json.Marshal(graph)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var again WorkflowGraph
	if err := json.Unmarshal(out, &again); err != nil {
		t.Fatalf("re-unmarshal: %v", err)
	}

	node := again.Nodes[0]
	if node.Data["title"] != "When a sale is created" || node.Data["color"] != "#10b981" {
		t.Fatalf("node data lost on round-trip: %#v", node.Data)
	}
	edge := again.Edges[0]
	if edge.ID != "e1" || edge.Label != "Yes" || edge.SourceOutput != "true" {
		t.Fatalf("edge presentation lost on round-trip: %#v", edge)
	}
}

func TestWorkflowGraphOmitsEmptyCanvasFields(t *testing.T) {
	out, err := json.Marshal(WorkflowGraph{
		Nodes: []Node{{ID: "a", Type: "erp-send-notification"}},
		Edges: []Edge{{Source: "a", Target: "b"}},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw struct {
		Nodes []map[string]any `json:"nodes"`
		Edges []map[string]any `json:"edges"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := raw.Nodes[0]["data"]; ok {
		t.Fatalf("empty node data should be omitted: %s", out)
	}
	for _, key := range []string{"id", "label"} {
		if _, ok := raw.Edges[0][key]; ok {
			t.Fatalf("empty edge %s should be omitted: %s", key, out)
		}
	}
}
