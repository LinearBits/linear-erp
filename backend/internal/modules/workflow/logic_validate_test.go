package workflow

import (
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestValidateLogicGraph_PricingResolveDefault(t *testing.T) {
	g, ok := platformDefaultGraph("pricing.resolve")
	if !ok {
		t.Fatal("missing platform graph")
	}
	if err := validateLogicGraph("pricing.resolve", &workflowbundle.Bundle{Graph: *g}); err != nil {
		t.Fatalf("expected valid default graph: %v", err)
	}
}

func TestValidateLogicGraph_DecisionTableNodeMustReferenceATableOfTheRule(t *testing.T) {
	graph := func(tableID string) wftypes.WorkflowGraph {
		return wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "tbl", Type: "decision-table", Metadata: map[string]string{"tableId": tableID}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{{Source: "in", Target: "tbl"}, {Source: "tbl", Target: "out"}},
		}
	}
	tables := []decisiontable.DecisionTable{{ID: "tbl-own", LogicKey: "loyalty.calculate"}}
	tests := []struct {
		name    string
		tableID string
		wantErr string
	}{
		{name: "a table of the rule", tableID: "tbl-own"},
		{name: "the template placeholder means the rule's own table", tableID: decisiontable.PlatformDefaultTableID},
		{name: "no table named means the rule's own table", tableID: ""},
		{name: "a table of another rule", tableID: "tbl-of-another-rule", wantErr: "not a table of this rule"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLogicGraph("loyalty.calculate", &workflowbundle.Bundle{Graph: graph(tt.tableID), Tables: tables})
			if tt.wantErr == "" && err != nil {
				t.Fatalf("expected valid graph, got %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("expected %q, got %v", tt.wantErr, err)
			}
		})
	}
}

// A decision-table node evaluates the table its settings name. A connection
// into its tableId input would hand it another reference when it runs, so the
// graph is not valid; the record the table evaluates still arrives over one.
func TestValidateLogicGraph_ADecisionTableTakesItsTableFromItsSettingsOnly(t *testing.T) {
	graph := func(extra ...wftypes.Edge) wftypes.WorkflowGraph {
		return wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "pick", Type: "cel-expression", Metadata: map[string]string{"expression": `"draft:tbl-own"`}},
				{ID: "tbl", Type: "decision-table", Metadata: map[string]string{"tableId": "tbl-own"}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: append([]wftypes.Edge{
				{Source: "in", SourceOutput: "payload", Target: "pick", TargetInput: "input"},
				{Source: "in", SourceOutput: "payload", Target: "tbl", TargetInput: "input"},
				{Source: "tbl", SourceOutput: "context", Target: "out", TargetInput: "result"},
			}, extra...),
		}
	}
	tables := []decisiontable.DecisionTable{{ID: "tbl-own", LogicKey: "loyalty.calculate"}}
	tests := []struct {
		name    string
		extra   []wftypes.Edge
		wantErr string
	}{
		{name: "the record arrives over a connection"},
		{name: "a step that only runs before the table", extra: []wftypes.Edge{{Source: "pick", Target: "tbl"}}},
		{
			name:    "the table reference arrives over a connection",
			extra:   []wftypes.Edge{{Source: "pick", SourceOutput: "output", Target: "tbl", TargetInput: "tableId"}},
			wantErr: `decision-table node "tbl" has a connection from node "pick" into its tableId input`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLogicGraph("loyalty.calculate", &workflowbundle.Bundle{Graph: graph(tt.extra...), Tables: tables})
			if tt.wantErr == "" && err != nil {
				t.Fatalf("expected valid graph, got %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("expected %q, got %v", tt.wantErr, err)
			}
		})
	}
}
