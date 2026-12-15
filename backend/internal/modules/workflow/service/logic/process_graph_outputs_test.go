package logic

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestExtractGraphOutputsFromNodeOutputs(t *testing.T) {
	table := func(id string) wftypes.Node { return wftypes.Node{ID: id, Type: "decision-table"} }
	tier := func(name string) map[string]any { return map[string]any{"output": map[string]any{"tier": name}} }
	for _, tc := range []struct {
		name      string
		nodes     []wftypes.Node // as the canvas saved them
		edges     []wftypes.Edge
		outputs   map[string]map[string]any
		wantZen   map[string]any
		wantLogic map[string]any
	}{
		{
			name:  "logic output next to a table whose context wins over its output",
			nodes: []wftypes.Node{{ID: "n1", Type: "logic-output"}, table("n2")},
			outputs: map[string]map[string]any{
				"n1": {"result": map[string]any{"approved": true}},
				"n2": {"output": map[string]any{"tier": "gold"}, "context": map[string]any{"score": 90}},
			},
			wantZen:   map[string]any{"score": 90},
			wantLogic: map[string]any{"approved": true},
		},
		{
			// The canvas saved the final table first. Reading the saved array
			// made the table that ran first the result.
			name:    "the table that ran last wins, not the one saved last",
			nodes:   []wftypes.Node{table("final"), table("first")},
			edges:   []wftypes.Edge{edge("first", "", "final", "")},
			outputs: map[string]map[string]any{"final": tier("gold"), "first": tier("silver")},
			wantZen: map[string]any{"tier": "gold"},
		},
		{
			// Reading the outputs map directly picked a different table from
			// run to run.
			name:  "a chain of tables always ends on its last one",
			nodes: []wftypes.Node{table("t4"), table("t1"), table("t6"), table("t3"), table("t5"), table("t2")},
			edges: []wftypes.Edge{
				edge("t1", "", "t2", ""), edge("t2", "", "t3", ""), edge("t3", "", "t4", ""),
				edge("t4", "", "t5", ""), edge("t5", "", "t6", ""),
			},
			outputs: map[string]map[string]any{
				"t1": tier("1"), "t2": tier("2"), "t3": tier("3"), "t4": tier("4"), "t5": tier("5"), "t6": tier("6"),
			},
			wantZen: map[string]any{"tier": "6"},
		},
		{
			name:    "a table that was skipped has no say",
			nodes:   []wftypes.Node{table("first"), table("untaken")},
			edges:   []wftypes.Edge{edge("first", "", "untaken", "")},
			outputs: map[string]map[string]any{"first": tier("silver")},
			wantZen: map[string]any{"tier": "silver"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zen, logicOut := extractGraphOutputsFromNodeOutputs(executionOrder(t, tc.nodes, tc.edges), tc.outputs)
			if !reflect.DeepEqual(zen, tc.wantZen) || !reflect.DeepEqual(logicOut, tc.wantLogic) {
				t.Fatalf("zen=%v logic=%v, want zen=%v logic=%v", zen, logicOut, tc.wantZen, tc.wantLogic)
			}
		})
	}
}

// executionOrder returns the nodes in the order a run executes them.
func executionOrder(t *testing.T, graphNodes []wftypes.Node, edges []wftypes.Edge) []wftypes.Node {
	t.Helper()
	svc := graphProcessService(newProcessRepoFake(), &wftypes.WorkflowGraph{})
	ordered, _, err := svc.processRunGraph(&ProcessRunRecord{
		LogicKey:   "proc",
		Checkpoint: wftypes.ProcessRunCheckpoint{Nodes: graphNodes, Edges: edges},
	})
	if err != nil {
		t.Fatalf("processRunGraph: %v", err)
	}
	return ordered
}

// A run whose final decision table was saved in front of an earlier one ends
// on the table that ran last, as the same graph does in a hybrid run.
func TestAdvanceLogicProcessRun_ResultIsTheLastExecutedDecisionTable(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{{ID: "final", Type: "decision-table"}, {ID: "first", Type: "decision-table"}},
		Edges: []wftypes.Edge{edge("first", "", "final", "")},
	}
	// Both tables are already checkpointed: the advance only has to finish.
	run := seedProcessRun(repo, logicProcessStatusPending, graph)
	run.NodeOutputs = map[string]map[string]any{
		"final": {"output": map[string]any{"tier": "gold"}},
		"first": {"output": map[string]any{"tier": "silver"}},
	}
	repo.runs[run.ID] = cloneRun(run)
	svc := graphProcessService(repo, &graph)

	done, err := svc.AdvanceLogicProcessRun(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if out := decodeOutput(t, done); done.Status != logicProcessStatusCompleted || out["tier"] != "gold" {
		t.Fatalf("status=%q error=%q output=%v, want the output of the table that ran last (gold)", done.Status, done.Error, out)
	}
}

func TestLogicProcessRunFromRecord(t *testing.T) {
	now := time.Now().UTC()
	rec := &ProcessRunRecord{
		ID: "run-1", LogicKey: "sales.approve", Status: "completed",
		Input: map[string]any{"x": 1}, Output: map[string]any{"y": 2},
		Trace: map[string]any{"steps": 1}, CreatedAt: now, UpdatedAt: now,
	}
	run := logicProcessRunFromRecord(rec)
	if run.ID != "run-1" || !json.Valid(run.Input) || !json.Valid(run.Output) {
		t.Fatalf("got %+v", run)
	}
}
