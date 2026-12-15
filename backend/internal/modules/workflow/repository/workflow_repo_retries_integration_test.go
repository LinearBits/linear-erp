//go:build integration

package repository

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// RetriesOf counts every retry of a run, deleted ones too (they keep their
// idempotency key), and names one still in progress.
func TestRetriesOfCountsTheRunsRetriesAndNamesTheLiveOne_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, wf, newExec := executionFixture(t)
	original := newExec(wftypes.StatusError, wftypes.ExecutionModeManual)
	if err := store.CreateExecution(ctx, original); err != nil {
		t.Fatalf("create original: %v", err)
	}
	if active, count, err := store.RetriesOf(ctx, wf.ID, original.ID); err != nil || active != "" || count != 0 {
		t.Fatalf("no retries yet: active=%q count=%d err=%v", active, count, err)
	}
	retry := func(status, key string) *wftypes.WorkflowExecution {
		e := newExec(status, wftypes.ExecutionModeRetry)
		e.RetryOf, e.DeduplicationKey = original.ID, key
		if err := store.CreateExecution(ctx, e); err != nil {
			t.Fatalf("create retry: %v", err)
		}
		return e
	}
	failed := retry(wftypes.StatusSubmitted, "retry:"+original.ID+":1")
	if _, err := store.pool.Exec(ctx, `UPDATE workflow_executions SET status = $2, deleted_at = NOW() WHERE id = $1`, failed.ID, wftypes.StatusError); err != nil {
		t.Fatalf("delete retry: %v", err)
	}
	live := retry(wftypes.StatusSubmitted, "retry:"+original.ID+":2")
	if active, count, err := store.RetriesOf(ctx, wf.ID, original.ID); err != nil || active != live.ID || count != 2 {
		t.Fatalf("RetriesOf = active %q count %d err %v, want %s and 2", active, count, err, live.ID)
	}
	duplicate := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeRetry)
	duplicate.RetryOf, duplicate.DeduplicationKey = original.ID, live.DeduplicationKey
	if err := store.CreateExecution(ctx, duplicate); err == nil {
		t.Fatal("a second retry in the same place of the sequence was stored")
	}
}
