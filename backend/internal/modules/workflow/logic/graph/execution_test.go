package graph

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestPrepareExecution_EveryDecisionTableNodeKeepsItsOwnTable(t *testing.T) {
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{
		{ID: "in", Type: "logic-input"},
		{ID: "prices", Type: "decision-table", Metadata: map[string]string{"tableId": "tbl-prices"}},
		{ID: "limits", Type: "decision-table", Metadata: map[string]string{"tableId": "tbl-limits"}},
		{ID: "unbound", Type: "decision-table"},
		{ID: "out", Type: "logic-output"},
	}}

	PrepareExecution(wf, "pricing.resolve", map[string]any{"quantity": 3.0})

	// The reference is handed over as data (opaque), like the rule's input:
	// the executor never reads a {{ }} template out of it.
	tableInput := func(node wftypes.Node) any {
		for _, input := range node.Inputs {
			if input.Name == "tableId" {
				opaque, _ := input.Value.(wftypes.Opaque)
				return opaque.Value
			}
		}
		return nil
	}
	if got := tableInput(wf.Nodes[1]); got != "tbl-prices" {
		t.Fatalf("first table node must evaluate its own table, got %v", got)
	}
	if got := tableInput(wf.Nodes[2]); got != "tbl-limits" {
		t.Fatalf("second table node must evaluate its own table, got %v", got)
	}
	if got := tableInput(wf.Nodes[3]); got != nil {
		t.Fatalf("a node without a table reference gets none invented, got %v", got)
	}
	for _, node := range wf.Nodes {
		if node.Metadata["logicKey"] != "pricing.resolve" {
			t.Fatalf("node %s must know its logic key", node.ID)
		}
	}
	opaque, _ := wf.Nodes[0].Inputs[0].Value.(wftypes.Opaque)
	payload, ok := opaque.Value.(map[string]any)
	if !ok || payload["quantity"] != 3.0 || payload["channel"] != "api" {
		t.Fatalf("logic-input must carry the input with the rule's defaults, got %v", wf.Nodes[0].Inputs)
	}
}

func TestUsesGraph(t *testing.T) {
	for key, want := range map[string]bool{
		"pricing.resolve":    true,
		"pos.session.close":  true,
		"sales.credit_check": false,
		"unknown.rule":       false,
	} {
		if got := UsesGraph(key); got != want {
			t.Errorf("UsesGraph(%q) = %v, want %v", key, got, want)
		}
	}
}
