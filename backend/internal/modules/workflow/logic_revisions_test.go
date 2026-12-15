package workflow

import (
	"encoding/json"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestLogicRevisionSnapshot_SkipsTemplateTables(t *testing.T) {
	bundle := &workflowbundle.Bundle{
		Key: "pricing.resolve",
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "n1", Type: "logic-input", Name: "In"}},
			Edges: []wftypes.Edge{},
		},
		Tables: []decisiontable.DecisionTable{
			{ID: "platform-default", Name: "Platform default", Content: json.RawMessage(`{"nodes":[]}`)},
			{ID: "tenant-default", Name: "Tenant default", Content: json.RawMessage(`{"nodes":[]}`)},
			{ID: "template-table", Name: "Installable template", Content: json.RawMessage(`{"nodes":[]}`)},
			{ID: "tenant-table-1", Name: "Custom", Content: json.RawMessage(`{"nodes":[{"id":"t1"}]}`)},
		},
	}

	snap := workflowbundle.Snapshot(bundle)
	if len(snap.Tables) != 1 {
		t.Fatalf("expected 1 tenant table, got %d", len(snap.Tables))
	}
	if snap.Tables[0].ID != "tenant-table-1" {
		t.Fatalf("unexpected table id %q", snap.Tables[0].ID)
	}
	if len(snap.Graph.Nodes) != 1 {
		t.Fatalf("expected graph nodes in snapshot")
	}
}

func TestLogicRevisionContent_RoundTrip(t *testing.T) {
	original := workflowbundle.RevisionContent{
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{{ID: "a", Type: "logic-output", Name: "Out"}},
		},
		Tables: []workflowbundle.RevisionTable{
			{ID: "tbl1", Name: "Rules", Content: json.RawMessage(`{"nodes":[]}`)},
		},
	}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded workflowbundle.RevisionContent
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Tables) != 1 || decoded.Tables[0].ID != "tbl1" {
		t.Fatalf("table round-trip failed: %+v", decoded.Tables)
	}
	if len(decoded.Graph.Nodes) != 1 {
		t.Fatalf("graph round-trip failed")
	}
}
