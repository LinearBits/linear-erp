package logic

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// approvalGraph is gate -> wait -(context)-> notify, wait -(result)-> out:
// "notify" stands for any step that must only run once the approval arrived.
func approvalGraph() wftypes.WorkflowGraph {
	return wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("gate", testEmitNode, map[string]any{"emit": map[string]any{"context": pausingContext(map[string]any{"amount": 900})}}),
			waitNode("wait", "approval.decision"),
			testNode("notify", testRecordNode, nil),
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("gate", "context", "wait", "context"),
			edge("wait", "context", "notify", "context"),
			edge("wait", "result", "out", "result"),
		},
	}
}

func startProcess(t *testing.T, ctx context.Context, svc *Service) *LogicProcessRun {
	t.Helper()
	run, err := svc.StartLogicProcess(ctx, "proc", StartLogicProcessRequest{Input: map[string]any{"amount": 900}})
	if err != nil {
		t.Fatalf("StartLogicProcess: %v", err)
	}
	return run
}

func decodeOutput(t *testing.T, run *LogicProcessRun) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(run.Output, &out); err != nil {
		t.Fatalf("decode output %s: %v", run.Output, err)
	}
	return out
}

// A duplicate or recovery job that reaches a waiting run must leave it alone.
// It used to claim the run, skip the wait node (whose pause marker was stored
// as its output) and execute the steps behind the approval with pre-signal
// data, ending the run before anyone had decided.
func TestAdvanceLogicProcessRun_WaitingRunAdvancesOnlyThroughItsSignal(t *testing.T) {
	repo := newProcessRepoFake()
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	run := startProcess(t, ctx, svc)
	if run.Status != logicProcessStatusWaiting || run.WaitSignalName != "approval.decision" || run.WaitNodeID != "wait" {
		t.Fatalf("run did not park on the approval step: %+v", run)
	}

	// The duplicate must not write anything: claiming the run, even to park it
	// again, would show it as running to a signal that arrives meanwhile (409)
	// and append another "waiting" step to its trace.
	parked := cloneRun(repo.runs[run.ID])
	writes := repo.updateCalls + repo.checkpointCalls
	for attempt := 1; attempt <= 2; attempt++ {
		again, err := svc.AdvanceLogicProcessRun(ctx, run.ID)
		if err != nil {
			t.Fatalf("duplicate advance %d: %v", attempt, err)
		}
		if again.Status != logicProcessStatusWaiting {
			t.Fatalf("duplicate advance %d moved the waiting run to %q (error %q)", attempt, again.Status, again.Error)
		}
		if got := repo.updateCalls + repo.checkpointCalls; got != writes {
			t.Fatalf("duplicate advance %d wrote the waiting run %d time(s)", attempt, got-writes)
		}
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"gate"}) {
		t.Fatalf("steps behind the approval ran without a signal: %v", got)
	}
	stored := repo.runs[run.ID]
	if !reflect.DeepEqual(stored, parked) {
		t.Fatalf("duplicate advances changed the waiting run:\n got %+v\nwant %+v", stored, parked)
	}
	if _, hasOutput := stored.NodeOutputs["wait"]; hasOutput || len(repo.executions) != 0 {
		t.Fatalf("waiting run was treated as progressed: wait output=%v executions=%d", stored.NodeOutputs["wait"], len(repo.executions))
	}

	done, err := svc.SignalLogicProcess(ctx, run.ID, SignalLogicProcessRequest{
		SignalName: "approval.decision",
		Payload:    map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted {
		t.Fatalf("signalled run: status=%q error=%q", done.Status, done.Error)
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"gate", "notify"}) {
		t.Fatalf("executed %v, want gate then notify exactly once", got)
	}
	notified, _ := ran.inputsOf("notify")["context"].(map[string]any)
	if notified["decision"] != "approved" || notified["signal_received"] != true {
		t.Fatalf("step behind the approval did not receive the decision: %v", notified)
	}
	if out := decodeOutput(t, done); out["decision"] != "approved" || out["amount"] != float64(900) {
		t.Fatalf("output = %v, want the paused context overlaid with the decision", out)
	}
}

// A run keeps the graph it started on. Republishing the rule while the run
// waits used to make the resume index the new topological order with the old
// step index: it ran a step that was added in front of the wait and the new
// tail, and never the step the run had actually been started with.
func TestSignalLogicProcess_ResumesOnTheGraphTheRunStartedOn(t *testing.T) {
	repo := newProcessRepoFake()
	published := approvalGraph()
	svc := graphProcessService(repo, &published)
	ctx, ran := withNodeRunLog(context.Background())

	run := startProcess(t, ctx, svc)
	if run.Status != logicProcessStatusWaiting {
		t.Fatalf("run did not park on the approval step: %+v", run)
	}

	// Republish: a step inserted before the wait, the tail step replaced.
	published = wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("gate", testEmitNode, map[string]any{"emit": map[string]any{"context": pausingContext(nil)}}),
			testNode("audit-v2", testRecordNode, nil),
			waitNode("wait", "approval.decision"),
			testNode("notify-v2", testRecordNode, nil),
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("gate", "context", "audit-v2", "context"),
			edge("gate", "context", "wait", "context"),
			edge("wait", "context", "notify-v2", "context"),
			edge("wait", "result", "out", "result"),
		},
	}

	done, err := svc.SignalLogicProcess(ctx, run.ID, SignalLogicProcessRequest{
		SignalName: "approval.decision", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted {
		t.Fatalf("signalled run: status=%q error=%q", done.Status, done.Error)
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"gate", "notify"}) {
		t.Fatalf("executed %v, want the steps of the graph the run started on (gate, notify)", got)
	}

	// A run started after the republish uses the new graph.
	ctx2, ran2 := withNodeRunLog(context.Background())
	if next := startProcess(t, ctx2, svc); next.Status != logicProcessStatusWaiting {
		t.Fatalf("new run did not park: %+v", next)
	}
	if got := ran2.executed(); !reflect.DeepEqual(got, []string{"gate", "audit-v2"}) {
		t.Fatalf("new run executed %v, want the republished graph (gate, audit-v2)", got)
	}
}

// Skip state survives a pause. cond takes its "true" branch, so A (on the
// "false" branch) is skipped before the wait. B follows A over a plain edge:
// once the run resumed, the forgotten skip of A let B run on the untaken
// branch.
func TestSignalLogicProcess_ResumeKeepsUntakenBranchSkipped(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("cond", testEmitNode, map[string]any{"emit": map[string]any{"true": pausingContext(nil)}}),
			testNode("A", testRecordNode, nil),
			waitNode("wait", "approval.decision"),
			testNode("B", testRecordNode, nil),
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("cond", "false", "A", "context"),
			edge("cond", "true", "wait", "context"),
			edge("A", "", "B", ""),
			edge("wait", "result", "out", "result"),
		},
	}
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	run := startProcess(t, ctx, svc)
	if run.Status != logicProcessStatusWaiting {
		t.Fatalf("run did not park on the approval step: %+v", run)
	}
	if got := repo.runs[run.ID].Checkpoint.Skipped; !reflect.DeepEqual(got, []string{"A"}) {
		t.Fatalf("checkpoint skipped = %v, want [A]", got)
	}

	done, err := svc.SignalLogicProcess(ctx, run.ID, SignalLogicProcessRequest{SignalName: "approval.decision"})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted {
		t.Fatalf("signalled run: status=%q error=%q", done.Status, done.Error)
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"cond"}) {
		t.Fatalf("executed %v: a step on the untaken branch ran after the resume", got)
	}
	if got := repo.runs[run.ID].Checkpoint.Skipped; !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Fatalf("checkpoint skipped = %v, want [A B]", got)
	}
}

// The graph prepared for execution (entry payload, logic key metadata) must
// not be written back into the pinned snapshot.
func TestAdvanceLogicProcessRun_PinnedGraphIsNotRewrittenByExecution(t *testing.T) {
	repo := newProcessRepoFake()
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)
	svc.hooks.PrepareLogicGraphExecution = func(wf *wftypes.Workflow, logicKey string, input map[string]any) {
		for i := range wf.Nodes {
			wf.Nodes[i].Metadata["logicKey"] = logicKey
			if wf.Nodes[i].ID == "out" {
				wf.Nodes[i].Inputs = []wftypes.Parameter{{Name: "payload", Value: input}}
			}
		}
	}

	run := startProcess(t, context.Background(), svc)
	if run.Status != logicProcessStatusWaiting {
		t.Fatalf("run did not park on the approval step: %+v", run)
	}
	for _, n := range repo.runs[run.ID].Checkpoint.Nodes {
		if _, leaked := n.Metadata["logicKey"]; leaked || (n.ID == "out" && len(n.Inputs) != 0) {
			t.Fatalf("execution state leaked into the pinned node %q: metadata=%v inputs=%v", n.ID, n.Metadata, n.Inputs)
		}
	}
}

// The wire shape of a run never carries the checkpoint.
func TestLogicProcessRun_DoesNotExposeTheCheckpoint(t *testing.T) {
	repo := newProcessRepoFake()
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)

	run := startProcess(t, context.Background(), svc)
	body, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(body, &wire); err != nil {
		t.Fatal(err)
	}
	trace, _ := wire["trace"].(map[string]any)
	if _, leaked := trace["checkpoint"]; leaked || trace["mode"] != "process" {
		t.Fatalf("trace on the wire = %v", trace)
	}
	for _, key := range []string{"checkpoint", "nodeOutputs", "graph"} {
		if _, leaked := wire[key]; leaked {
			t.Fatalf("run JSON exposes %q: %s", key, body)
		}
	}
}
