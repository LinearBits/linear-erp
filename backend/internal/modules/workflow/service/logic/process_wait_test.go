package logic

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// limitedApprovalGraph is approvalGraph with a time limit on its wait step.
func limitedApprovalGraph(waitTimeoutMs string) *wftypes.WorkflowGraph {
	graph := approvalGraph()
	graph.Nodes[1].Metadata["waitTimeoutMs"] = waitTimeoutMs
	return &graph
}

// expiredWaitingRun stores a run parked on the "wait" step whose time limit
// ran out a minute ago.
func expiredWaitingRun(repo *processRepoFake) time.Time {
	waitingRun(repo)
	deadline := time.Now().Add(-time.Minute).UTC().Truncate(time.Microsecond)
	repo.runs["run-1"].Checkpoint.WaitDeadline = &deadline
	return deadline
}

// The time limit of a wait step becomes a deadline that is stored with the
// run, so any worker, and any replica, can tell when the wait is over.
func TestAdvanceLogicProcessRun_WaitStepWithATimeLimitStoresItsDeadline(t *testing.T) {
	repo := newProcessRepoFake()
	svc := graphProcessService(repo, limitedApprovalGraph("90000"))

	before := time.Now()
	run := startProcess(t, context.Background(), svc)
	after := time.Now()

	if run.Status != logicProcessStatusWaiting || run.WaitDeadline == nil {
		t.Fatalf("a wait with a time limit must report its deadline while it waits: %+v", run)
	}
	stored := repo.runs[run.ID].Checkpoint.WaitDeadline
	if stored == nil || !stored.Equal(*run.WaitDeadline) {
		t.Fatalf("stored deadline %v, reported %v", stored, run.WaitDeadline)
	}
	earliest, latest := before.Add(90*time.Second).Add(-time.Millisecond), after.Add(90*time.Second)
	if stored.Before(earliest) || stored.After(latest) {
		t.Fatalf("deadline %v is not 90s after the pause (%v .. %v)", stored, earliest, latest)
	}
}

func TestAdvanceLogicProcessRun_WaitStepWithoutATimeLimitHasNoDeadline(t *testing.T) {
	repo := newProcessRepoFake()
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)

	run := startProcess(t, context.Background(), svc)

	if run.Status != logicProcessStatusWaiting || run.WaitDeadline != nil || repo.runs[run.ID].Checkpoint.WaitDeadline != nil {
		t.Fatalf("a wait without a time limit must not get a deadline: %+v", run)
	}
}

// The recovery pass hands a run whose wait has timed out to an advance. The
// advance fails the run; it never carries it past the step nobody answered.
func TestAdvanceLogicProcessRun_FailsARunWhoseWaitTimedOut(t *testing.T) {
	repo := newProcessRepoFake()
	deadline := expiredWaitingRun(repo)
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}

	wantError := `wait step "wait" timed out: signal "approval.decision" did not arrive by ` + deadline.Format(time.RFC3339)
	if run.Status != logicProcessStatusFailed || run.Error != wantError || run.CompletedAt == nil || run.WaitDeadline != nil {
		t.Fatalf("timed-out run: status=%q error=%q completedAt=%v deadline=%v, want error %q",
			run.Status, run.Error, run.CompletedAt, run.WaitDeadline, wantError)
	}
	if got := ran.executed(); len(got) != 0 {
		t.Fatalf("no step may run after a wait that timed out, executed %v", got)
	}
	var statuses []string
	for _, step := range traceSteps(t, run) {
		statuses = append(statuses, step["node_id"].(string)+":"+step["status"].(string))
		if step["node_id"] == "wait" && step["error"] != wantError {
			t.Fatalf("the wait step of the trace must carry the reason, got %v", step["error"])
		}
	}
	if want := []string{"gate:completed", "wait:error"}; !reflect.DeepEqual(statuses, want) {
		t.Fatalf("trace = %v, want %v", statuses, want)
	}
	if stored := repo.runs["run-1"]; stored.Status != logicProcessStatusFailed || len(stored.NodeOutputs["wait"]) != 0 {
		t.Fatalf("stored run: status=%q wait output=%v", stored.Status, stored.NodeOutputs["wait"])
	}
	if len(repo.executions) != 1 || repo.executions[0].Status != logicProcessStatusFailed {
		t.Fatalf("the failed run must be recorded once in the execution history, got %d records", len(repo.executions))
	}

	// A second pass over the same run finds it finished and changes nothing.
	if _, err := svc.AdvanceLogicProcessRun(ctx, "run-1"); err != nil || len(repo.executions) != 1 {
		t.Fatalf("second advance: err=%v executions=%d", err, len(repo.executions))
	}
}

func TestAdvanceLogicProcessRun_LeavesARunWaitingBeforeItsDeadline(t *testing.T) {
	repo := newProcessRepoFake()
	waitingRun(repo)
	deadline := time.Now().Add(time.Hour)
	repo.runs["run-1"].Checkpoint.WaitDeadline = &deadline
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusWaiting || repo.runs["run-1"].Status != logicProcessStatusWaiting || repo.updateCalls != 0 {
		t.Fatalf("a run inside its time limit must be left alone: status=%q writes=%d", run.Status, repo.updateCalls)
	}
}

// A decision that arrives after the deadline does not resume the run, even
// when the recovery pass has not reached the run yet: the late signal fails it
// and is told why.
func TestSignalLogicProcess_ALateSignalFailsTheRunInsteadOfResumingIt(t *testing.T) {
	repo := newProcessRepoFake()
	deadline := expiredWaitingRun(repo)
	graph := approvalGraph()
	svc := graphProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(context.Background())

	_, err := svc.SignalLogicProcess(ctx, "run-1", SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})

	var conflict *apperr.AppError
	if !apperr.IsConflict(err) || !errors.As(err, &conflict) || !strings.Contains(conflict.Message, `wait step "wait" timed out`) {
		t.Fatalf("late signal: err=%v, want a conflict that names the timed-out wait", err)
	}
	details, _ := conflict.Details.(map[string]any)
	if details["waitNodeId"] != "wait" || details["waitSignalName"] != "approval.decision" {
		t.Fatalf("conflict details = %v", conflict.Details)
	}
	if got, _ := details["waitDeadline"].(*time.Time); got == nil || !got.Equal(deadline) {
		t.Fatalf("conflict must carry the deadline %v, got %v", deadline, details["waitDeadline"])
	}
	stored := repo.runs["run-1"]
	if stored.Status != logicProcessStatusFailed || stored.Output["decision"] != nil || len(stored.NodeOutputs["wait"]) != 0 {
		t.Fatalf("late signal must fail the run without applying the decision: %+v", stored)
	}
	if got := ran.executed(); len(got) != 0 {
		t.Fatalf("no step may run after a late signal, executed %v", got)
	}
	if len(repo.executions) != 1 {
		t.Fatalf("the failed run must be recorded once in the execution history, got %d records", len(repo.executions))
	}
}

// A signal inside the time limit resumes the run, and the deadline of the
// answered step does not linger on the run.
func TestSignalLogicProcess_ASignalInsideTheTimeLimitResumesTheRun(t *testing.T) {
	repo := newProcessRepoFake()
	svc := graphProcessService(repo, limitedApprovalGraph("90000"))
	run := startProcess(t, context.Background(), svc)

	done, err := svc.SignalLogicProcess(context.Background(), run.ID, SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted || done.WaitDeadline != nil || repo.runs[run.ID].Checkpoint.WaitDeadline != nil {
		t.Fatalf("answered run: status=%q error=%q deadline=%v", done.Status, done.Error, done.WaitDeadline)
	}
}

func TestWaitExpired(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Second), now.Add(time.Second)
	for _, tc := range []struct {
		name     string
		status   string
		deadline *time.Time
		want     bool
	}{
		{"waiting past its deadline", logicProcessStatusWaiting, &past, true},
		{"waiting exactly at its deadline", logicProcessStatusWaiting, &now, true},
		{"waiting before its deadline", logicProcessStatusWaiting, &future, false},
		{"waiting without a limit", logicProcessStatusWaiting, nil, false},
		{"pending with a stale deadline", logicProcessStatusPending, &past, false},
		{"already failed", logicProcessStatusFailed, &past, false},
		{"cancelled while waiting", logicProcessStatusCancelled, &past, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &ProcessRunRecord{Status: tc.status}
			rec.Checkpoint.WaitDeadline = tc.deadline
			if got := waitExpired(rec, now); got != tc.want {
				t.Fatalf("waitExpired = %v, want %v", got, tc.want)
			}
		})
	}
}
