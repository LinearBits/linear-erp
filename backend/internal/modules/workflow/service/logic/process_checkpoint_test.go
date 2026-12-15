package logic

import (
	"context"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestRestoreTraceStepsAcceptsJSONShape(t *testing.T) {
	steps := restoreTraceSteps(map[string]any{"steps": []any{map[string]any{"node_id": "a"}, "junk"}})
	if len(steps) != 1 || steps[0]["node_id"] != "a" {
		t.Fatalf("steps=%v", steps)
	}
	if len(restoreTraceSteps(nil)) != 0 {
		t.Fatal("nil trace")
	}
}

func TestAdvanceLogicProcessRun_CheckpointsEachNode(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		{ID: "a", Type: "logic-output"}, {ID: "b", Type: "logic-output"},
	}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := processService(repo, graph, true)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != logicProcessStatusCompleted || repo.checkpoints != 2 {
		t.Fatalf("status=%s checkpoints=%d", run.Status, repo.checkpoints)
	}
}

func TestAdvanceLogicProcessRun_StopsWhenClaimLost(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		{ID: "a", Type: "logic-output"}, {ID: "b", Type: "logic-output"},
	}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := processService(repo, graph, true)
	svc.hooks.WithTx = func(ctx context.Context, fn func(context.Context) error) error {
		if err := fn(ctx); err != nil {
			return err
		}
		// Another worker reclaims right after our claim commits.
		repo.runs["run-1"].UpdatedAt = repo.runs["run-1"].UpdatedAt.Add(1)
		return nil
	}
	if _, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1"); err == nil {
		t.Fatal("lost claim returned unpersisted progress")
	}
	if got := repo.runs["run-1"]; got.Status != logicProcessStatusRunning || got.StepIndex != 0 {
		t.Fatalf("stale worker overwrote the run: status=%s step=%d", got.Status, got.StepIndex)
	}
}

func TestAdvanceLogicProcessRun_SurfacesStateWriteFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		graph   wftypes.WorkflowGraph
		graphOK bool
	}{
		{"missing graph", wftypes.WorkflowGraph{}, false},
		{"waiting", wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "wait", Type: "logic-wait-signal"}}}, true},
		{"completed", wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "output", Type: "logic-output"}}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newProcessRepoFake()
			seedProcessRun(repo, logicProcessStatusPending, tc.graph)
			repo.failUpdateAt = 2
			svc := processService(repo, tc.graph, tc.graphOK)
			if _, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1"); err == nil {
				t.Fatal("state write failure returned success")
			}
			if got := repo.runs["run-1"].Status; got != logicProcessStatusRunning {
				t.Fatalf("unpersisted status reported as saved: %s", got)
			}
		})
	}
}

func TestAdvanceLogicProcessRun_DoesNotOverwriteReclaimedCompletion(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "output", Type: "logic-output"}}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := processService(repo, graph, true)
	repo.onCheckpoint = func() {
		repo.runs["run-1"].UpdatedAt = repo.runs["run-1"].UpdatedAt.Add(time.Second)
	}
	if _, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1"); err == nil {
		t.Fatal("stale worker reported completion after its claim was lost")
	}
	if got := repo.runs["run-1"].Status; got != logicProcessStatusRunning {
		t.Fatalf("stale worker overwrote the reclaimed run: %s", got)
	}
}

func TestAdvanceLogicProcessRun_StopsAfterCheckpointWriteFailure(t *testing.T) {
	repo := newProcessRepoFake()
	repo.failCheckpointAt = 1
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{
		{ID: "a", Type: "logic-output"}, {ID: "b", Type: "logic-output"},
	}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := processService(repo, graph, true)
	if _, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1"); err == nil {
		t.Fatal("checkpoint write failure returned success")
	}
	if repo.checkpointCalls != 1 || repo.runs["run-1"].Status != logicProcessStatusRunning || len(repo.executions) != 0 {
		t.Fatalf("execution continued after checkpoint failure: attempts=%d status=%s executions=%d",
			repo.checkpointCalls, repo.runs["run-1"].Status, len(repo.executions))
	}
}
