//go:build integration

package repository

import (
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// The step-by-step write of a running execution, against PostgreSQL: a run
// that is executing can be read with the state of each of its nodes; the
// snapshot never lands on a run that has ended or was cancelled; and the run's
// final write replaces it.
func TestExecutionProgress_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, _, newExec := executionFixture(t)
	statusesOf := func(id string) map[string]string {
		t.Helper()
		got, err := store.GetExecution(ctx, id)
		if err != nil {
			t.Fatalf("get execution: %v", err)
		}
		state := map[string]string{"": got.Status}
		for _, node := range got.NodeExecutions {
			state[node.NodeID] = node.Status
		}
		return state
	}
	started := time.Now()
	midRun := []wftypes.NodeExecution{
		{NodeID: "n1", Status: wftypes.StatusCompleted, Outputs: map[string]any{"total": 3, "apiKey": "sk-live-123"}},
		{NodeID: "n2", Status: wftypes.StatusExecuting, StartedAt: &started},
		{NodeID: "n3", Status: wftypes.StatusPending},
	}

	run := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeManual)
	if err := store.CreateExecution(ctx, run); err != nil {
		t.Fatalf("create execution: %v", err)
	}
	if running, err := store.MarkExecutionRunning(ctx, run.ID, started); err != nil || !running {
		t.Fatalf("mark running: %v %v", running, err)
	}
	if saved, err := store.SaveExecutionProgress(ctx, run.ID, midRun); err != nil || !saved {
		t.Fatalf("save progress: saved=%v err=%v", saved, err)
	}
	want := map[string]string{"": wftypes.StatusExecuting, "n1": wftypes.StatusCompleted, "n2": wftypes.StatusExecuting, "n3": wftypes.StatusPending}
	if got := statusesOf(run.ID); len(got) != len(want) || got["n2"] != want["n2"] || got["n3"] != want["n3"] || got[""] != want[""] {
		t.Fatalf("mid-run read = %v, want %v", got, want)
	}
	got, err := store.GetExecution(ctx, run.ID)
	if err != nil || got.NodeExecutions[0].Outputs["apiKey"] == "sk-live-123" || got.NodeExecutions[1].StartedAt == nil {
		t.Fatalf("stored progress = %+v (%v)", got.NodeExecutions, err)
	}
	if got.Definition == nil || len(got.Definition.Nodes) == 0 {
		t.Fatalf("progress must leave the definition snapshot alone: %+v", got.Definition)
	}

	// The final write replaces the snapshot; a late snapshot then changes nothing.
	ended := time.Now()
	final := *run
	final.Status, final.EndedAt = wftypes.StatusCompleted, &ended
	final.NodeExecutions = []wftypes.NodeExecution{
		{NodeID: "n1", Status: wftypes.StatusCompleted}, {NodeID: "n2", Status: wftypes.StatusCompleted}, {NodeID: "n3", Status: wftypes.StatusSkipped},
	}
	if err := store.UpdateExecution(ctx, &final); err != nil {
		t.Fatalf("final write: %v", err)
	}
	if final.Status != wftypes.StatusCompleted || final.EndedAt == nil {
		t.Fatalf("the final write handed back status=%q endedAt=%v for a run it ended itself", final.Status, final.EndedAt)
	}
	if saved, err := store.SaveExecutionProgress(ctx, run.ID, midRun); err != nil || saved {
		t.Fatalf("a snapshot landed on a finished run: saved=%v err=%v", saved, err)
	}
	if got := statusesOf(run.ID); got[""] != wftypes.StatusCompleted || got["n2"] != wftypes.StatusCompleted || got["n3"] != wftypes.StatusSkipped {
		t.Fatalf("final record = %v", got)
	}

	// A cancelled run keeps what it had.
	cancelled := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeManual)
	cancelled.DeduplicationKey = "progress:" + cancelled.ID
	if err := store.CreateExecution(ctx, cancelled); err != nil {
		t.Fatalf("create execution: %v", err)
	}
	if ok, err := store.CancelExecution(ctx, cancelled.ID); err != nil || !ok {
		t.Fatalf("cancel: %v %v", ok, err)
	}
	if saved, err := store.SaveExecutionProgress(ctx, cancelled.ID, midRun); err != nil || saved {
		t.Fatalf("a snapshot landed on a cancelled run: saved=%v err=%v", saved, err)
	}
	if got := statusesOf(cancelled.ID); len(got) != 1 {
		t.Fatalf("cancelled run = %v", got)
	}

	// Its executor finishing later stores the node results and is told that
	// the run stays cancelled, with its idempotency key, whichever write it is.
	for name, write := range map[string]func(*wftypes.WorkflowExecution) error{
		"final write": func(e *wftypes.WorkflowExecution) error { return store.UpdateExecution(ctx, e) },
		"release":     func(e *wftypes.WorkflowExecution) error { return store.ReleaseExecution(ctx, e) },
	} {
		late := *cancelled
		late.Status, late.Error, late.EndedAt = wftypes.StatusCompleted, "", &ended
		late.DeduplicationKey = ""
		late.NodeExecutions = []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted}}
		if err := write(&late); err != nil {
			t.Fatalf("%s on a cancelled run: %v", name, err)
		}
		if late.Status != wftypes.StatusCancelled || late.DeduplicationKey != cancelled.DeduplicationKey || late.EndedAt == nil {
			t.Fatalf("%s handed back status=%q key=%q endedAt=%v, want what the row holds (cancelled, %q)",
				name, late.Status, late.DeduplicationKey, late.EndedAt, cancelled.DeduplicationKey)
		}
		if got := statusesOf(cancelled.ID); got[""] != wftypes.StatusCancelled || got["n1"] != wftypes.StatusCompleted {
			t.Fatalf("%s: cancelled run = %v", name, got)
		}
	}
}
