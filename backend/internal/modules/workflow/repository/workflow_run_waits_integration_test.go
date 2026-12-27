//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A run that waited longer than a run timeout (an approval decided the next
// day) resumes with a run timeout of its own: the stale-run reaper must not
// fail it as overrun the moment it is back to executing, which would also
// cancel it through its heartbeat. Its first start is kept on the record, and
// a resumed part that really overruns is still failed.
func TestResumedRunIsNotReapedAsOverrun_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, _, newExec := executionFixture(t)
	run := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeManual)
	run.Input = &wftypes.RunInput{StartedBy: "u-1", ActingAs: "user:u-1"}
	if err := store.CreateExecution(ctx, run); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM workflow_run_waits WHERE execution_id = $1`, run.ID)
	})
	firstStart := time.Now().Add(-2 * time.Hour).Truncate(time.Microsecond)
	if running, err := store.MarkExecutionRunning(ctx, run.ID, firstStart); err != nil || !running {
		t.Fatalf("mark running: running=%v err=%v", running, err)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE workflow_executions SET status = $2 WHERE id = $1`, run.ID, wftypes.StatusWaiting); err != nil {
		t.Fatalf("park: %v", err)
	}
	due := time.Now().Add(-time.Minute)
	if err := store.InsertRunWait(ctx, &wftypes.RunWait{
		ExecutionID: run.ID, TenantID: run.TenantID, CompanyID: run.CompanyID, NodeID: "n1", ResumeAt: &due, SealedOutputs: "sealed-text",
	}); err != nil {
		t.Fatalf("insert wait: %v", err)
	}

	sysCtx := tenant.WithScope(ctx, tenant.Scope{Role: "platform_admin"})
	waits, err := store.ClaimDueRunWaits(sysCtx, 1000, time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	claimed := false
	for _, w := range waits {
		if w.ExecutionID == run.ID {
			claimed = w.SealedOutputs == "sealed-text"
		}
	}
	if !claimed {
		t.Fatalf("the due wait was not claimed: %+v", waits)
	}

	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, 15*time.Minute, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	got, err := store.GetExecution(ctx, run.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != wftypes.StatusExecuting {
		t.Fatalf("resumed run after sweep = %s (%q), want it still executing", got.Status, got.Error)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(firstStart) {
		t.Fatalf("started_at = %v, want the first start %v kept", got.StartedAt, firstStart)
	}
	if got.Input == nil || got.Input.ActingAs != "user:u-1" {
		t.Fatalf("run input after resume = %+v, want it kept", got.Input)
	}

	// The resumed part itself overran.
	if _, err := store.pool.Exec(ctx,
		`UPDATE workflow_executions SET input_params = jsonb_set(input_params, '{`+resumedAtInputKey+`}', to_jsonb(NOW() - interval '1 hour')) WHERE id = $1`,
		run.ID); err != nil {
		t.Fatalf("backdate resumption: %v", err)
	}
	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, 15*time.Minute, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if got, err := store.GetExecution(ctx, run.ID); err != nil || got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunOverran {
		t.Fatalf("overrun resumed run = %+v (err %v), want it failed as overrun", got, err)
	}
}
