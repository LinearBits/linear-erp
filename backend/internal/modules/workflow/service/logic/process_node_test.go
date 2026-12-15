package logic

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func singleNodeGraph(nodeType string) wftypes.WorkflowGraph {
	return wftypes.WorkflowGraph{Nodes: []wftypes.Node{testNode("step", nodeType, nil)}}
}

// A node that never returns must not hold the run and its worker for ever:
// the heartbeat keeps the lease fresh, so nothing else would ever stop it.
func TestAdvanceLogicProcessRun_NodeTimeoutFailsTheRun(t *testing.T) {
	repo := newProcessRepoFake()
	graph := singleNodeGraph(testBlockNode)
	// The node's own timeout setting, as the automation executor reads it.
	graph.Nodes[0].Metadata["timeoutMs"] = "100"
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)

	type result struct {
		run *LogicProcessRun
		err error
	}
	finished := make(chan result, 1)
	go func() {
		run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
		finished <- result{run, err}
	}()

	var got result
	select {
	case got = <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("a node that never returns kept the run executing past its timeout")
	}
	if got.err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", got.err)
	}
	if got.run.Status != logicProcessStatusFailed || !strings.Contains(got.run.Error, `node "step" timed out after 100ms`) {
		t.Fatalf("timed-out run: status=%q error=%q", got.run.Status, got.run.Error)
	}
	if stored := repo.runs["run-1"]; stored.Status != logicProcessStatusFailed || stored.CompletedAt == nil {
		t.Fatalf("timeout was not persisted as a finished run: %+v", stored)
	}
	steps := traceSteps(t, got.run)
	if len(steps) != 1 || steps[0]["status"] != processStepError {
		t.Fatalf("trace steps = %v", steps)
	}
}

// A panicking node used to unwind to the worker: the run stayed "running",
// went stale, was reclaimed and panicked again, with nothing to stop the loop.
func TestAdvanceLogicProcessRun_NodePanicFailsTheRun(t *testing.T) {
	repo := newProcessRepoFake()
	graph := singleNodeGraph(testPanicNode)
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, `node "step" panicked: boom in step`) {
		t.Fatalf("panicked run: status=%q error=%q", run.Status, run.Error)
	}
	if stored := repo.runs["run-1"]; stored.Status != logicProcessStatusFailed || len(repo.executions) != 1 {
		t.Fatalf("panic was not persisted as a failed run: status=%s executions=%d", stored.Status, len(repo.executions))
	}
}

// A panic before the node executes (here while the runner asks a step how long
// it plans to wait) is contained the same way.
func TestAdvanceLogicProcessRun_PanicBeforeTheNodeRunsFailsTheRun(t *testing.T) {
	repo := newProcessRepoFake()
	graph := singleNodeGraph(testPlanNode)
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)
	ctx, log := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, "panicked: bad plan") {
		t.Fatalf("panicked run: status=%q error=%q", run.Status, run.Error)
	}
	if ran := log.executed(); len(ran) != 0 {
		t.Fatalf("the step must not have executed, ran %v", ran)
	}
}

// Errors are stored and returned to API clients, so they are redacted.
func TestAdvanceLogicProcessRun_RedactsSecretsInNodeErrors(t *testing.T) {
	repo := newProcessRepoFake()
	const failure = "GET https://api.example.test/v1?api_key=sk-live-12345 failed"
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{testNode("step", testFailNode, map[string]any{"error": failure})}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := graphProcessService(repo, &graph)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, "failed") || strings.Contains(run.Error, "sk-live-12345") {
		t.Fatalf("secret leaked into the run error: status=%q error=%q", run.Status, run.Error)
	}
	if step := traceSteps(t, run)[0]; strings.Contains(step["error"].(string), "sk-live-12345") {
		t.Fatalf("secret leaked into the trace: %v", step)
	}
}

func staleRun(repo *processRepoFake, graph wftypes.WorkflowGraph, reclaims int) {
	run := seedProcessRun(repo, logicProcessStatusRunning, graph)
	run.UpdatedAt = time.Now().UTC().Add(-2 * wftypes.ProcessRunStaleLease)
	run.Checkpoint.Reclaims = reclaims
	repo.runs[run.ID] = cloneRun(run)
}

// A run whose worker keeps dying on the same step (a crash no recover can
// catch) is reclaimed a bounded number of times and then failed.
func TestAdvanceLogicProcessRun_AbandonsRunThatKeepsBeingReclaimed(t *testing.T) {
	repo := newProcessRepoFake()
	graph := singleNodeGraph(testRecordNode)
	staleRun(repo, graph, maxProcessRunReclaims)
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, "abandoned") || run.CompletedAt == nil {
		t.Fatalf("poisoned run: status=%q error=%q completedAt=%v", run.Status, run.Error, run.CompletedAt)
	}
	if got := ran.executed(); len(got) != 0 {
		t.Fatalf("abandoned run executed %v", got)
	}
	if stored := repo.runs["run-1"]; stored.Status != logicProcessStatusFailed || len(repo.executions) != 1 {
		t.Fatalf("abandoned run not persisted: status=%s executions=%d", stored.Status, len(repo.executions))
	}
}

// Each reclaim is counted when the run is claimed, and progress clears the
// count: only reclaims with no step completed in between add up.
func TestAdvanceLogicProcessRun_CountsReclaimsUntilAStepCompletes(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("first", testRecordNode, nil),
			waitNode("wait", "approval.decision"),
		},
		Edges: []wftypes.Edge{edge("first", "context", "wait", "context")},
	}
	graph.Nodes[0].Inputs = []wftypes.Parameter{{Name: "context", Value: pausingContext(nil)}}
	staleRun(repo, graph, maxProcessRunReclaims-1)
	svc := graphProcessService(repo, &graph)

	reclaimsAtClaim := -1
	svc.hooks.WithTx = func(ctx context.Context, fn func(context.Context) error) error {
		err := fn(ctx)
		if reclaimsAtClaim < 0 {
			reclaimsAtClaim = repo.runs["run-1"].Checkpoint.Reclaims
		}
		return err
	}
	ctx, ran := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if reclaimsAtClaim != maxProcessRunReclaims {
		t.Fatalf("reclaims stored with the claim = %d, want %d", reclaimsAtClaim, maxProcessRunReclaims)
	}
	if run.Status != logicProcessStatusWaiting || !reflect.DeepEqual(ran.executed(), []string{"first"}) {
		t.Fatalf("reclaimed run: status=%q error=%q executed=%v", run.Status, run.Error, ran.executed())
	}
	if got := repo.runs["run-1"].Checkpoint.Reclaims; got != 0 {
		t.Fatalf("reclaims after a completed step = %d, want 0", got)
	}
}
