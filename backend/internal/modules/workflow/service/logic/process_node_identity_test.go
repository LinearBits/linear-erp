package logic

import (
	"context"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// The runner tells the input resolver which run a node belongs to, so a
// template on workflow.* or execution.* in a process node reads the logic
// key, the workflow the graph came from and the id of the run. A process run
// only starts on a published graph, so the workflow reads as active.
func TestAdvanceLogicProcessRun_ResolvesInputsWithTheRunIdentity(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		testNode("step", testRecordNode, map[string]any{
			"context": "{{ workflow.name }} / {{ workflow.id }} / {{ execution.id }} / {{ workflow.active }}",
		}),
	}}
	seeded := seedProcessRun(repo, logicProcessStatusPending, graph)
	if seeded.LogicKey == "" || seeded.Checkpoint.WorkflowID == "" || seeded.ID == "" {
		t.Fatalf("the seeded run must have an identity to read: %+v", seeded)
	}
	svc := graphProcessService(repo, &graph)
	ctx, log := withNodeRunLog(context.Background())

	if _, err := svc.AdvanceLogicProcessRun(ctx, seeded.ID); err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	want := seeded.LogicKey + " / " + seeded.Checkpoint.WorkflowID + " / " + seeded.ID + " / true"
	if got := log.inputsOf("step")["context"]; got != want {
		t.Fatalf("the step read the run identity as %q, want %q", got, want)
	}
}
