package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// waitingRun stores a run parked on the "wait" step of approvalGraph.
func waitingRun(repo *processRepoFake) {
	run := seedProcessRun(repo, logicProcessStatusWaiting, approvalGraph())
	run.WaitNodeID = "wait"
	run.WaitSignalName = "approval.decision"
	run.StepIndex = 1
	run.NodeOutputs["gate"] = map[string]any{"context": pausingContext(map[string]any{"amount": 900})}
	run.Checkpoint.WaitContext = pausingContext(map[string]any{"amount": 900})
	run.Trace = processTrace(run.Checkpoint, []map[string]any{
		{"node_id": "gate", "type": testEmitNode, "status": processStepCompleted},
		{"node_id": "wait", "type": waitSignalNodeType, "status": processStepWaiting},
	})
	repo.runs[run.ID] = cloneRun(run)
}

func TestSignalLogicProcess_RejectsSignalsTheRunIsNotWaitingFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  SignalLogicProcessRequest
	}{
		{"another signal", SignalLogicProcessRequest{SignalName: "session.recount"}},
		{"no signal name", SignalLogicProcessRequest{}},
		{"another signal at the awaited step", SignalLogicProcessRequest{SignalName: "session.recount", WaitNodeID: "wait"}},
		{"the awaited signal at another step", SignalLogicProcessRequest{SignalName: "approval.decision", WaitNodeID: "gate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newProcessRepoFake()
			waitingRun(repo)
			graph := approvalGraph()
			svc := graphProcessService(repo, &graph)

			tc.req.Payload = map[string]any{"decision": "approved"}
			_, err := svc.SignalLogicProcess(context.Background(), "run-1", tc.req)
			if !apperr.IsConflict(err) {
				t.Fatalf("signal %+v: err=%v, want a conflict", tc.req, err)
			}
			wantDetails := map[string]any{"waitNodeId": "wait", "waitSignalName": "approval.decision"}
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || !reflect.DeepEqual(appErr.Details, wantDetails) {
				t.Fatalf("conflict does not name the awaited step and signal: %+v", appErr)
			}
			stored := repo.runs["run-1"]
			if stored.Status != logicProcessStatusWaiting || stored.WaitSignalName != "approval.decision" || len(stored.NodeOutputs["wait"]) != 0 {
				t.Fatalf("rejected signal changed the run: %+v", stored)
			}
		})
	}
}

func TestSignalLogicProcess_RejectsRunsThatAreNotWaiting(t *testing.T) {
	for _, status := range []string{
		logicProcessStatusPending, logicProcessStatusRunning,
		logicProcessStatusCompleted, logicProcessStatusFailed, logicProcessStatusCancelled,
	} {
		t.Run(status, func(t *testing.T) {
			repo := newProcessRepoFake()
			seedProcessRun(repo, status, approvalGraph())
			graph := approvalGraph()
			svc := graphProcessService(repo, &graph)

			_, err := svc.SignalLogicProcess(context.Background(), "run-1", SignalLogicProcessRequest{SignalName: "approval.decision"})
			if !apperr.IsConflict(err) {
				t.Fatalf("signal on a %s run: err=%v, want a conflict", status, err)
			}
			if got := repo.runs["run-1"].Status; got != status {
				t.Fatalf("rejected signal moved the run from %s to %s", status, got)
			}
		})
	}
}

func TestSignalLogicProcess_UnknownRunIsNotFound(t *testing.T) {
	graph := approvalGraph()
	svc := graphProcessService(newProcessRepoFake(), &graph)
	_, err := svc.SignalLogicProcess(context.Background(), "missing", SignalLogicProcessRequest{SignalName: "approval.decision"})
	if !apperr.IsNotFound(err) {
		t.Fatalf("signal on an unknown run: err=%v, want not found", err)
	}
}

// The awaited signal becomes the wait step's output (paused context overlaid
// with the payload), the step is shown as completed, and a second delivery of
// the same decision finds nothing to resume.
func TestSignalLogicProcess_AppliesThePayloadOnce(t *testing.T) {
	repo := newProcessRepoFake()
	waitingRun(repo)
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	done, err := svc.SignalLogicProcess(ctx, "run-1", SignalLogicProcessRequest{
		SignalName: "approval.decision",
		Payload:    map[string]any{"decision": "rejected", "reason": "over budget"},
	})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted || done.WaitNodeID != "" || done.WaitSignalName != "" {
		t.Fatalf("signalled run: %+v", done)
	}
	want := map[string]any{
		"require_recount": true, "amount": float64(900),
		"decision": "rejected", "reason": "over budget", "signal_received": true,
	}
	if out := decodeOutput(t, done); !reflect.DeepEqual(out, want) {
		t.Fatalf("output = %v, want %v", out, want)
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"notify"}) {
		t.Fatalf("executed %v, want only the step behind the wait", got)
	}
	var statuses []any
	for _, step := range traceSteps(t, done) {
		statuses = append(statuses, step["node_id"].(string)+":"+step["status"].(string))
	}
	wantSteps := []any{"gate:completed", "wait:completed", "notify:completed", "out:completed"}
	if !reflect.DeepEqual(statuses, wantSteps) {
		t.Fatalf("trace = %v, want %v", statuses, wantSteps)
	}
	if stored := repo.runs["run-1"]; stored.Checkpoint.WaitContext != nil {
		t.Fatalf("wait context kept after the signal: %v", stored.Checkpoint.WaitContext)
	}

	_, err = svc.SignalLogicProcess(ctx, "run-1", SignalLogicProcessRequest{
		SignalName: "approval.decision", Payload: map[string]any{"decision": "approved"},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("second delivery: err=%v, want a conflict", err)
	}
	if out := repo.runs["run-1"].Output; out["decision"] != "rejected" {
		t.Fatalf("second delivery overwrote the decision: %v", out)
	}
}

// A wait step whose skipWhen rule holds for the context it receives passes
// through and the run completes without a signal.
func TestAdvanceLogicProcessRun_WaitStepPassesThroughWhenNoPauseIsRequested(t *testing.T) {
	repo := newProcessRepoFake()
	wait := waitNode("wait", "approval.decision")
	wait.Metadata["skipWhen"] = "auto_approve == true"
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("gate", testEmitNode, map[string]any{"emit": map[string]any{"context": map[string]any{"auto_approve": true}}}),
			wait,
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("gate", "context", "wait", "context"),
			edge("wait", "result", "out", "result"),
		},
	}
	svc := graphProcessService(repo, &graph)

	run := startProcess(t, context.Background(), svc)
	if run.Status != logicProcessStatusCompleted || run.WaitSignalName != "" {
		t.Fatalf("passthrough run: status=%q error=%q wait=%q", run.Status, run.Error, run.WaitSignalName)
	}
}

// Two approval levels that wait for the same signal name: the name cannot
// tell them apart, so a decision that is delivered twice (a double click, a
// client retry) used to answer the second level as well. A request that names
// the step it answers is a conflict once the run has moved on.
func TestSignalLogicProcess_RepeatedDecisionDoesNotAnswerTheNextWaitStep(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			testNode("gate", testEmitNode, map[string]any{"emit": map[string]any{"context": pausingContext(nil)}}),
			waitNode("level-1", "approval.decision"),
			waitNode("level-2", "approval.decision"),
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("gate", "context", "level-1", "context"),
			edge("level-1", "context", "level-2", "context"),
			edge("level-2", "result", "out", "result"),
		},
	}
	svc := graphProcessService(repo, &graph)
	ctx := context.Background()

	run := startProcess(t, ctx, svc)
	if run.Status != logicProcessStatusWaiting || run.WaitNodeID != "level-1" {
		t.Fatalf("run did not park on the first level: %+v", run)
	}
	firstLevel := SignalLogicProcessRequest{
		SignalName: run.WaitSignalName, WaitNodeID: run.WaitNodeID, Payload: map[string]any{"decision": "approved"},
	}
	run, err := svc.SignalLogicProcess(ctx, run.ID, firstLevel)
	if err != nil {
		t.Fatalf("first level decision: %v", err)
	}
	if run.Status != logicProcessStatusWaiting || run.WaitNodeID != "level-2" || run.WaitSignalName != "approval.decision" {
		t.Fatalf("run did not park on the second level: %+v", run)
	}

	_, err = svc.SignalLogicProcess(ctx, run.ID, firstLevel)
	if !apperr.IsConflict(err) {
		t.Fatalf("repeated first level decision: err=%v, want a conflict", err)
	}
	wantDetails := map[string]any{"waitNodeId": "level-2", "waitSignalName": "approval.decision"}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || !reflect.DeepEqual(appErr.Details, wantDetails) {
		t.Fatalf("conflict does not name the step the run is at: %+v", appErr)
	}
	stored := repo.runs[run.ID]
	if _, answered := stored.NodeOutputs["level-2"]; answered || stored.Status != logicProcessStatusWaiting || stored.WaitNodeID != "level-2" {
		t.Fatalf("the repeated decision answered the second level: status=%q waitNode=%q outputs=%v",
			stored.Status, stored.WaitNodeID, stored.NodeOutputs["level-2"])
	}

	done, err := svc.SignalLogicProcess(ctx, run.ID, SignalLogicProcessRequest{
		SignalName: run.WaitSignalName, WaitNodeID: run.WaitNodeID, Payload: map[string]any{"decision": "rejected"},
	})
	if err != nil {
		t.Fatalf("second level decision: %v", err)
	}
	if out := decodeOutput(t, done); done.Status != logicProcessStatusCompleted || out["decision"] != "rejected" {
		t.Fatalf("second level decision: status=%q error=%q output=%v", done.Status, done.Error, out)
	}
}

// Only a wait step can pause a run, and its pause must name the signal that
// resumes it: a signal request names what it answers, so a run parked on a
// nameless pause would wait for ever. Such a pause is an error instead.
func TestReadProcessPause(t *testing.T) {
	held := map[string]any{"amount": float64(900)}
	wait := wftypes.Node{ID: "wait", Type: waitSignalNodeType}
	for _, tc := range []struct {
		name    string
		node    wftypes.Node
		outputs map[string]any
		want    *processPause
		wantErr string
	}{
		{
			name:    "named pause",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseContextOutput: held},
			want:    &processPause{signalName: "approval.decision", context: held},
		},
		{
			name:    "signal name is trimmed",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: " approval.decision "},
			want:    &processPause{signalName: "approval.decision"},
		},
		{
			name:    "passthrough",
			node:    wait,
			outputs: map[string]any{"context": held, "result": held},
		},
		{
			name:    "pause marker is not true",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: "true", nodes.ProcessPauseSignalOutput: "approval.decision"},
		},
		{
			name:    "only a wait step can pause",
			node:    wftypes.Node{ID: "table", Type: "decision-table"},
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision"},
		},
		{
			name:    "no signal name",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseContextOutput: held},
			wantErr: `wait node "wait" paused without naming its signal`,
		},
		{
			name:    "blank signal name",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "  "},
			wantErr: `wait node "wait" paused without naming its signal`,
		},
		{
			name:    "signal name is not a string",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: 7},
			wantErr: `wait node "wait" paused without naming its signal`,
		},
		{
			name:    "pause with a time limit",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseTimeoutOutput: float64(90000)},
			want:    &processPause{signalName: "approval.decision", timeout: 90 * time.Second},
		},
		{
			name:    "time limit is not a number",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseTimeoutOutput: "soon"},
			wantErr: `wait node "wait" paused with an invalid timeout_ms`,
		},
		{
			name:    "time limit is not positive",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseTimeoutOutput: float64(0)},
			wantErr: `wait node "wait" paused with an invalid timeout_ms`,
		},
		{
			// Rounded to a duration this would be zero, which means "no limit".
			name:    "time limit is shorter than a millisecond",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseTimeoutOutput: 0.0000001},
			wantErr: `wait node "wait" paused with an invalid timeout_ms`,
		},
		{
			name:    "time limit is longer than a run may wait",
			node:    wait,
			outputs: map[string]any{nodes.ProcessPauseOutput: true, nodes.ProcessPauseSignalOutput: "approval.decision", nodes.ProcessPauseTimeoutOutput: float64(nodes.MaxProcessWait.Milliseconds()) * 2},
			wantErr: `wait node "wait" paused with an invalid timeout_ms`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readProcessPause(tc.node, nodes.NodeResult{Outputs: tc.outputs})
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr || got != nil {
					t.Fatalf("pause=%+v err=%v, want error %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("pause=%+v err=%v, want %+v", got, err, tc.want)
			}
		})
	}
}
