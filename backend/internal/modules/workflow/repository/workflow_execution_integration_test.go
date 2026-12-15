//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A run's progress updates carry only status and results; how it started
// (mode, retry link, input parameters, idempotency key) must survive them so
// a retry can replay the original inputs.
func TestExecutionStartFieldsSurviveUpdates_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(base))
	var tenantID, companyID string
	if err := pool.QueryRow(tenant.BypassContext(base), `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	owner := uuid.NewString()
	ctx := tenant.WithScope(tenant.BypassContext(base), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: owner, Role: "manager"})
	store := NewWorkflowStore(pool)
	now := time.Now()
	wf := &wftypes.Workflow{ID: uuid.NewString(), Name: "execution-fields-test", Trigger: "manual", Enabled: true,
		TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflow_execution_data WHERE execution_id IN (SELECT id FROM workflow_executions WHERE workflow_id = $1)`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_executions WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_shares WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflows WHERE id = $1`, wf.ID)
	})

	exec := &wftypes.WorkflowExecution{
		ID: uuid.NewString(), WorkflowID: wf.ID, Status: wftypes.StatusSubmitted,
		NodeExecutions: []wftypes.NodeExecution{},
		Mode:           wftypes.ExecutionModeTest, RetryOf: uuid.NewString(),
		Input:            &wftypes.RunInput{Parameters: map[string]any{"order_id": "o-1"}, TriggerKind: wftypes.TriggerKindERPEvent, Trigger: "enc:v1:sealed"},
		DeduplicationKey: "key-" + uuid.NewString(),
		TenantID:         tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateExecution(ctx, exec); err != nil {
		t.Fatalf("create execution: %v", err)
	}

	// The executor's result knows nothing of how the run started.
	ended := time.Now()
	result := &wftypes.WorkflowExecution{
		ID: exec.ID, WorkflowID: wf.ID, Status: wftypes.StatusCompleted,
		NodeExecutions: []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted}},
		EndedAt:        &ended, TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: ended,
	}
	if err := store.UpdateExecution(ctx, result); err != nil {
		t.Fatalf("update execution: %v", err)
	}

	got, err := store.GetExecution(ctx, exec.ID)
	if err != nil {
		t.Fatalf("get execution: %v", err)
	}
	if got.Status != wftypes.StatusCompleted || len(got.NodeExecutions) != 1 {
		t.Fatalf("progress not recorded: %+v", got)
	}
	if got.Mode != exec.Mode || got.RetryOf != exec.RetryOf || got.DeduplicationKey != exec.DeduplicationKey {
		t.Fatalf("start fields overwritten: mode=%q retryOf=%q key=%q", got.Mode, got.RetryOf, got.DeduplicationKey)
	}
	if got.Input == nil || got.Input.Parameters["order_id"] != "o-1" || got.Input.Trigger != "enc:v1:sealed" {
		t.Fatalf("run input lost: %+v", got.Input)
	}
	if got.TenantID != tenantID || got.CompanyID != companyID {
		t.Fatalf("execution scope lost: tenant=%q company=%q", got.TenantID, got.CompanyID)
	}

	manual := &wftypes.WorkflowExecution{
		ID: uuid.NewString(), WorkflowID: wf.ID, Status: wftypes.StatusSubmitted,
		NodeExecutions: []wftypes.NodeExecution{},
		TenantID:       tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateExecution(ctx, manual); err != nil {
		t.Fatalf("create manual execution: %v", err)
	}
	if got, err := store.GetExecution(ctx, manual.ID); err != nil || got.Mode != wftypes.ExecutionModeManual || got.Input != nil {
		t.Fatalf("manual run: mode=%q input=%v err=%v", got.Mode, got.Input, err)
	}
}

// executionFixture creates a workflow owned by a fresh user in the first
// company of the integration database and returns a store, the owner's
// context and a constructor for execution rows of that workflow.
func executionFixture(t *testing.T) (store *WorkflowStore, ctx context.Context, wf *wftypes.Workflow, newExec func(status, mode string) *wftypes.WorkflowExecution) {
	t.Helper()
	base, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(base))
	var tenantID, companyID string
	if err := pool.QueryRow(tenant.BypassContext(base), `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	owner := uuid.NewString()
	ctx = tenant.WithScope(tenant.BypassContext(base), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: owner, Role: "manager"})
	store = NewWorkflowStore(pool)
	now := time.Now()
	wf = &wftypes.Workflow{ID: uuid.NewString(), Name: "execution-lifecycle-test", Trigger: "manual", Enabled: true,
		Nodes:    []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}},
		TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM workflow_execution_data WHERE execution_id IN (SELECT id FROM workflow_executions WHERE workflow_id = $1)`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_executions WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflow_shares WHERE workflow_id = $1`, wf.ID)
		_, _ = pool.Exec(c, `DELETE FROM workflows WHERE id = $1`, wf.ID)
	})
	graph := wf.Graph()
	newExec = func(status, mode string) *wftypes.WorkflowExecution {
		at := time.Now()
		return &wftypes.WorkflowExecution{
			ID: uuid.NewString(), WorkflowID: wf.ID, Status: status, Mode: mode,
			NodeExecutions: []wftypes.NodeExecution{}, Definition: &graph, WorkflowVersion: "2026-10-08T10:00:00Z",
			RuntimeVersion: "go-runtime/1", TenantID: tenantID, CompanyID: companyID, CreatedAt: at, UpdatedAt: at,
		}
	}
	return store, ctx, wf, newExec
}

// A cancelled run keeps the node results it produced and its definition
// snapshot, and every run records when it started and on which runtime.
func TestExecutionLifecycleWrites_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, _, newExec := executionFixture(t)

	run := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeManual)
	if err := store.CreateExecution(ctx, run); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.CreateExecution(ctx, run); err != wftypes.ErrExecutionExists {
		t.Fatalf("second insert of the same id: %v, want ErrExecutionExists", err)
	}
	started := time.Now().UTC().Truncate(time.Microsecond)
	if running, err := store.MarkExecutionRunning(ctx, run.ID, started); err != nil || !running {
		t.Fatalf("mark running: running=%v err=%v", running, err)
	}
	if running, err := store.MarkExecutionRunning(ctx, run.ID, started); err != nil || running {
		t.Fatalf("a run can only be claimed once: running=%v err=%v", running, err)
	}
	if alive, err := store.TouchExecution(ctx, run.ID); err != nil || !alive {
		t.Fatalf("heartbeat: alive=%v err=%v", alive, err)
	}
	if cancelled, err := store.CancelExecution(ctx, run.ID); err != nil || !cancelled {
		t.Fatalf("cancel: cancelled=%v err=%v", cancelled, err)
	}
	if alive, err := store.TouchExecution(ctx, run.ID); err != nil || alive {
		t.Fatalf("heartbeat after cancel must report the run stopped: alive=%v err=%v", alive, err)
	}

	ended := time.Now()
	final := *run
	final.Status, final.EndedAt, final.UpdatedAt, final.Definition = wftypes.StatusCompleted, &ended, ended, nil
	final.NodeExecutions = []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted, Outputs: map[string]any{"total": 5}}}
	if err := store.UpdateExecution(ctx, &final); err != nil {
		t.Fatalf("final write of a cancelled run: %v", err)
	}
	got, err := store.GetExecution(ctx, run.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != wftypes.StatusCancelled {
		t.Fatalf("status = %q, a cancelled run stays cancelled", got.Status)
	}
	if len(got.NodeExecutions) != 1 || got.NodeExecutions[0].NodeID != "n1" {
		t.Fatalf("node results lost: %+v", got.NodeExecutions)
	}
	if got.Definition == nil || len(got.Definition.Nodes) != 1 {
		t.Fatalf("definition snapshot lost: %+v", got.Definition)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(started) || got.RuntimeVersion != "go-runtime/1" {
		t.Fatalf("startedAt=%v runtimeVersion=%q, want both recorded", got.StartedAt, got.RuntimeVersion)
	}
}

// Filters apply before paging, the total counts every match, and runs of a
// private workflow are hidden from members who cannot open it.
func TestExecutionListFiltersAndVisibility_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, wf, newExec := executionFixture(t)
	for i := 0; i < 5; i++ {
		if err := store.CreateExecution(ctx, newExec(wftypes.StatusCompleted, wftypes.ExecutionModeEvent)); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	failed := newExec(wftypes.StatusError, wftypes.ExecutionModeEvent)
	failed.CreatedAt = failed.CreatedAt.Add(-time.Hour) // older than every completed run
	if err := store.CreateExecution(ctx, failed); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := store.CreateExecution(ctx, newExec(wftypes.StatusCompleted, wftypes.ExecutionModeTest)); err != nil {
		t.Fatalf("create: %v", err)
	}

	page, err := store.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: wf.ID, Status: wftypes.StatusError, Page: 1, Size: 2})
	if err != nil || page.Total != 1 || len(page.Executions) != 1 || page.Executions[0].ID != failed.ID {
		t.Fatalf("status filter: total=%d rows=%d err=%v, want the one failed run although it is the oldest", page.Total, len(page.Executions), err)
	}
	page, err = store.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: wf.ID, Page: 2, Size: 4})
	if err != nil || page.Total != 6 || len(page.Executions) != 2 {
		t.Fatalf("production history page 2: total=%d rows=%d err=%v, want total 6 and 2 rows", page.Total, len(page.Executions), err)
	}
	page, err = store.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: wf.ID, IncludeTest: true, Size: 50})
	if err != nil || page.Total != 7 {
		t.Fatalf("with test runs: total=%d err=%v, want 7", page.Total, err)
	}
	page, err = store.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: wf.ID, Mode: wftypes.ExecutionModeTest, Size: 50})
	if err != nil || page.Total != 1 {
		t.Fatalf("mode=test: total=%d err=%v, want 1", page.Total, err)
	}

	// A new workflow is private to its owner until it is shared.
	stranger := tenant.WithScope(ctx, tenant.Scope{TenantID: wf.TenantID, CompanyID: wf.CompanyID, UserID: uuid.NewString(), Role: "manager"})
	page, err = store.ListExecutions(stranger, wftypes.ExecutionListFilter{WorkflowID: wf.ID, IncludeTest: true, Size: 50})
	if err != nil || page.Total != 0 || len(page.Executions) != 0 {
		t.Fatalf("a member who cannot open the workflow sees %d of its runs (err %v)", page.Total, err)
	}
	if _, err := store.GetExecution(stranger, failed.ID); err != NotFound() {
		t.Fatalf("a member who cannot open the workflow read its run: %v", err)
	}
	if _, err := store.CancelExecution(stranger, failed.ID); err != NotFound() {
		t.Fatalf("a member who cannot open the workflow reached its run through cancel: %v", err)
	}
	if got, err := store.GetExecution(ctx, failed.ID); err != nil || got.ID != failed.ID {
		t.Fatalf("the owner must still read the run: %v", err)
	}
}

// silence backdates a run's last heartbeat on the database clock, the only
// clock liveness is judged by.
func silence(t *testing.T, store *WorkflowStore, ctx context.Context, execID string, d time.Duration) {
	t.Helper()
	if _, err := store.pool.Exec(ctx,
		`UPDATE workflow_executions SET updated_at = NOW() - make_interval(secs => $2) WHERE id = $1`, execID, d.Seconds()); err != nil {
		t.Fatalf("backdate heartbeat: %v", err)
	}
}

// The reaper fails silent runs and releases their idempotency key; the next
// delivery of that key reclaims the row instead of being swallowed. Silence is
// measured from the heartbeat the database stamped, whatever UpdatedAt the
// application sends.
func TestStaleExecutionSweepAndReclaim_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, wf, newExec := executionFixture(t)
	key := "key-" + uuid.NewString()
	dead := newExec(wftypes.StatusExecuting, wftypes.ExecutionModeEvent)
	dead.DeduplicationKey = key
	alive := newExec(wftypes.StatusExecuting, wftypes.ExecutionModeEvent)
	// An application clock an hour behind must not make a fresh run look dead.
	alive.UpdatedAt = time.Now().Add(-time.Hour)
	for _, e := range []*wftypes.WorkflowExecution{dead, alive} {
		if err := store.CreateExecution(ctx, e); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	silence(t, store, ctx, dead.ID, 10*time.Minute)

	redelivery := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeEvent)
	redelivery.ID, redelivery.DeduplicationKey = dead.ID, key
	if err := store.CreateExecution(ctx, redelivery); err != wftypes.ErrExecutionExists {
		t.Fatalf("redelivery insert: %v, want ErrExecutionExists", err)
	}

	sysCtx := tenant.WithScope(ctx, tenant.Scope{Role: "platform_admin"})
	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, time.Hour, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	got, err := store.GetExecution(ctx, dead.ID)
	if err != nil || got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunInterrupted || got.DeduplicationKey != "" {
		t.Fatalf("dead run after sweep = %+v (err %v), want interrupted with the key released", got, err)
	}
	if got, err := store.GetExecution(ctx, alive.ID); err != nil || got.Status != wftypes.StatusExecuting {
		t.Fatalf("a run with a fresh heartbeat was failed: %+v (err %v)", got, err)
	}

	if reclaimed, err := store.ReclaimExecution(ctx, redelivery, 2*time.Minute); err != nil || !reclaimed {
		t.Fatalf("reclaim of a released reservation: reclaimed=%v err=%v", reclaimed, err)
	}
	got, err = store.GetReservedExecution(ctx, dead.ID)
	if err != nil || got.Status != wftypes.StatusSubmitted || got.Error != "" || got.DeduplicationKey != key || got.WorkflowID != wf.ID {
		t.Fatalf("reclaimed row = %+v (err %v), want a fresh submitted run under its key", got, err)
	}
	if reclaimed, err := store.ReclaimExecution(ctx, redelivery, 2*time.Minute); err != nil || reclaimed {
		t.Fatalf("a live reservation was reclaimed twice: reclaimed=%v err=%v", reclaimed, err)
	}

	// The second way to lose a reservation: still "running", but silent.
	silence(t, store, ctx, dead.ID, 10*time.Minute)
	if reclaimed, err := store.ReclaimExecution(ctx, redelivery, 2*time.Minute); err != nil || !reclaimed {
		t.Fatalf("reclaim of a silent reservation: reclaimed=%v err=%v", reclaimed, err)
	}

	// A run that started long ago and still heartbeats has overrun every limit.
	overrun := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeEvent)
	if err := store.CreateExecution(ctx, overrun); err != nil {
		t.Fatalf("create: %v", err)
	}
	if running, err := store.MarkExecutionRunning(ctx, overrun.ID, time.Now().Add(-2*time.Hour)); err != nil || !running {
		t.Fatalf("mark running: running=%v err=%v", running, err)
	}
	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, time.Hour, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if got, err := store.GetExecution(ctx, overrun.ID); err != nil || got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunOverran {
		t.Fatalf("overrun run after sweep = %+v (err %v), want it failed as overrun", got, err)
	}
}

// A run that did not reach an outcome of its own (stopped by a graceful
// shutdown, or never started because the queue was full) gives its key back
// with its final write, so the redelivered trigger runs in the same row. A run
// that did reach an outcome, or that was cancelled by a user, keeps the key.
func TestReleasedExecutionIsReclaimedByRedelivery_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	store, ctx, _, newExec := executionFixture(t)
	finish := func(e *wftypes.WorkflowExecution, status, message string) *wftypes.WorkflowExecution {
		ended := time.Now()
		final := *e
		final.Status, final.Error, final.EndedAt, final.Definition = status, message, &ended, nil
		final.NodeExecutions = []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted}}
		return &final
	}
	start := func() *wftypes.WorkflowExecution {
		run := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeEvent)
		run.DeduplicationKey = "key-" + uuid.NewString()
		if err := store.CreateExecution(ctx, run); err != nil {
			t.Fatalf("create: %v", err)
		}
		if running, err := store.MarkExecutionRunning(ctx, run.ID, time.Now()); err != nil || !running {
			t.Fatalf("mark running: running=%v err=%v", running, err)
		}
		return run
	}
	redeliver := func(run *wftypes.WorkflowExecution) bool {
		again := newExec(wftypes.StatusSubmitted, wftypes.ExecutionModeEvent)
		again.ID, again.DeduplicationKey = run.ID, run.DeduplicationKey
		if err := store.CreateExecution(ctx, again); err != wftypes.ErrExecutionExists {
			t.Fatalf("redelivery insert: %v, want ErrExecutionExists", err)
		}
		reclaimed, err := store.ReclaimExecution(ctx, again, 2*time.Minute)
		if err != nil {
			t.Fatalf("reclaim: %v", err)
		}
		return reclaimed
	}

	interrupted := start()
	if err := store.ReleaseExecution(ctx, finish(interrupted, wftypes.StatusError, wftypes.ErrorRunInterrupted)); err != nil {
		t.Fatalf("release: %v", err)
	}
	got, err := store.GetReservedExecution(ctx, interrupted.ID)
	if err != nil || got.Status != wftypes.StatusError || got.Error != wftypes.ErrorRunInterrupted || got.DeduplicationKey != "" || len(got.NodeExecutions) != 1 {
		t.Fatalf("interrupted run = %+v (err %v), want the error, its node results and no key", got, err)
	}
	if !redeliver(interrupted) {
		t.Fatal("the redelivered trigger of an interrupted run was not allowed to run")
	}
	if got, err := store.GetReservedExecution(ctx, interrupted.ID); err != nil || got.Status != wftypes.StatusSubmitted || got.DeduplicationKey != interrupted.DeduplicationKey || len(got.NodeExecutions) != 0 {
		t.Fatalf("reclaimed row = %+v (err %v), want a fresh submitted run under its key", got, err)
	}

	failed := start()
	if err := store.UpdateExecution(ctx, finish(failed, wftypes.StatusError, "smtp down")); err != nil {
		t.Fatalf("final write: %v", err)
	}
	if redeliver(failed) {
		t.Fatal("a run that failed on its own was run again by a redelivery")
	}

	cancelled := start()
	if ok, err := store.CancelExecution(ctx, cancelled.ID); err != nil || !ok {
		t.Fatalf("cancel: cancelled=%v err=%v", ok, err)
	}
	if err := store.ReleaseExecution(ctx, finish(cancelled, wftypes.StatusError, wftypes.ErrorRunInterrupted)); err != nil {
		t.Fatalf("release after cancel: %v", err)
	}
	if got, err := store.GetReservedExecution(ctx, cancelled.ID); err != nil || got.Status != wftypes.StatusCancelled || got.DeduplicationKey != cancelled.DeduplicationKey {
		t.Fatalf("cancelled run = %+v (err %v), want it to stay cancelled and keep its key", got, err)
	}
}

// A run of the ERP event trigger queue belongs to the queue: the stale-run
// sweep does not fail it however long it waits or runs, a keyed start of
// another path cannot reclaim its row, the worker's claim hands it over with
// the input it was queued with, and the queue's own recovery fails it without
// releasing its key. The claim and both sweeps work across tenants, so the
// whole test runs in a transaction that is rolled back.
func TestEventTriggerQueueRows_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	base, cancel := context.WithTimeout(tenant.BypassContext(context.Background()), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, base)
	tx, err := pool.Begin(base)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tenantID, companyID, owner := uuid.NewString(), "queue-"+uuid.NewString(), uuid.NewString()
	sysCtx := db.ContextWithTx(base, tx)
	ctx := db.ContextWithTx(tenant.WithScope(base, tenant.Scope{TenantID: tenantID, CompanyID: companyID}), tx)
	if _, err := tx.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Event queue test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Event queue test', 'USD')`,
		companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	store := NewWorkflowStore(pool)
	now := time.Now()
	wf := &wftypes.Workflow{ID: uuid.NewString(), Name: "event-queue-test", Trigger: "manual", Enabled: true,
		Nodes:    []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}},
		TenantID: tenantID, CompanyID: companyID, CreatedBy: owner, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateWorkflow(ctx, wf); err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	key := "key-" + uuid.NewString()
	queued := &wftypes.WorkflowExecution{
		ID: uuid.NewString(), WorkflowID: wf.ID, Status: wftypes.StatusSubmitted, Mode: wftypes.ExecutionModeEvent,
		NodeExecutions: []wftypes.NodeExecution{}, RuntimeVersion: "go-runtime/1", DeduplicationKey: key,
		Input: &wftypes.RunInput{
			TriggerKind:  wftypes.TriggerKindERPEvent,
			EventTrigger: json.RawMessage(`{"EventType":"order.created","EntityID":"o-1"}`),
			EventOrigin:  &wftypes.EventOrigin{WorkflowID: wf.ID, Depth: 1},
		},
		TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateExecution(ctx, queued); err != nil {
		t.Fatalf("create queued run: %v", err)
	}
	// Older than every other row, so the claim below takes this one, and
	// silent and old enough for both rules of the stale-run sweep.
	age := func() {
		t.Helper()
		if _, err := tx.Exec(sysCtx, `UPDATE workflow_executions
			SET created_at = '2000-01-01', started_at = CASE WHEN started_at IS NULL THEN NULL ELSE '2000-01-01'::timestamptz END,
			    updated_at = NOW() - interval '10 minutes'
			WHERE id = $1`, queued.ID); err != nil {
			t.Fatalf("age the queued run: %v", err)
		}
	}
	age()

	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, time.Hour, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	keyed := *queued
	keyed.Input = &wftypes.RunInput{Parameters: map[string]any{"order_id": "o-1"}}
	if reclaimed, err := store.ReclaimExecution(ctx, &keyed, 2*time.Minute); err != nil || reclaimed {
		t.Fatalf("a keyed start reclaimed a queued run: reclaimed=%v err=%v", reclaimed, err)
	}
	waiting, err := store.GetReservedExecution(ctx, queued.ID)
	if err != nil || waiting.Status != wftypes.StatusSubmitted || waiting.DeduplicationKey != key || !waiting.Input.Queued() {
		t.Fatalf("queued run after the sweep and the reclaim = %+v (err %v), want it still waiting under its key", waiting, err)
	}

	claimed, err := store.ClaimEventTriggerExecution(sysCtx, 10)
	if err != nil || claimed == nil || claimed.ID != queued.ID {
		t.Fatalf("claim = %+v, %v, want the queued run", claimed, err)
	}
	if claimed.Status != wftypes.StatusExecuting || claimed.StartedAt == nil || claimed.Mode != wftypes.ExecutionModeEvent ||
		claimed.RuntimeVersion != "go-runtime/1" || claimed.DeduplicationKey != key ||
		claimed.WorkflowID != wf.ID || claimed.TenantID != tenantID || claimed.CompanyID != companyID {
		t.Fatalf("claimed run = %+v, want it executing with its start fields and scope", claimed)
	}
	if !claimed.Input.Queued() || claimed.Input.EventOrigin == nil || claimed.Input.EventOrigin.WorkflowID != wf.ID ||
		claimed.Input.EventOrigin.Depth != 1 || !strings.Contains(string(claimed.Input.EventTrigger), "order.created") {
		t.Fatalf("claimed input = %+v, want the queued event and its origin", claimed.Input)
	}

	// Executing and silent: the sweep still leaves it to the queue's recovery.
	age()
	if _, err := store.FailStaleExecutions(sysCtx, 2*time.Minute, time.Hour, 1000); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if got, err := store.GetReservedExecution(ctx, queued.ID); err != nil || got.Status != wftypes.StatusExecuting {
		t.Fatalf("claimed run after the sweep = %+v (err %v), want it left executing", got, err)
	}
	if n, err := store.MarkInterruptedEventTriggers(sysCtx, time.Now().Add(-5*time.Minute)); err != nil || n < 1 {
		t.Fatalf("recovery: marked=%d err=%v, want the silent run marked", n, err)
	}
	got, err := store.GetReservedExecution(ctx, queued.ID)
	if err != nil || got.Status != wftypes.StatusError || got.Error == "" || got.EndedAt == nil || got.DeduplicationKey != key {
		t.Fatalf("interrupted queued run = %+v (err %v), want it failed with its key kept", got, err)
	}
	if again, err := store.ClaimEventTriggerExecution(sysCtx, 10); err != nil || (again != nil && again.ID == queued.ID) {
		t.Fatalf("an interrupted run was claimed again: %+v, %v", again, err)
	}
}
