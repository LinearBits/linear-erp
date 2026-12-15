package workflowsvc

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// These tests cover where the ERP event trigger queue meets the run lifecycle
// every other start path uses: a queued run executes through the same execute,
// and the queue, not the idempotency reservation or the stale-run reaper,
// decides what happens to its rows.

const queuedSaleKey = "sale.created:s-1:wf-1:2026-10-05T09:00:00Z"

// queueSale delivers the saleCreated event to wf-1 under key and returns the
// id of its queue row.
func queueSale(t *testing.T, svc *Service, key string) string {
	t.Helper()
	origin := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}
	if err := svc.QueueERPTrigger(systemCtx(), "wf-1", *saleCreated(), origin, key); err != nil {
		t.Fatalf("QueueERPTrigger: %v", err)
	}
	return idempotentExecutionID(runTenant, runCompany, key)
}

// claimQueued is the queue worker's claim: the oldest submitted queue row.
func claimQueued(t *testing.T, repo Repository) *wftypes.WorkflowExecution {
	t.Helper()
	row, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(context.Background()), maxTenantConcurrentRuns)
	if err != nil || row == nil {
		t.Fatalf("claim = %v, %v, want a queued run", row, err)
	}
	return row
}

// lookupScopeRepo records the scope each workflow lookup is made under.
type lookupScopeRepo struct {
	*memoryRepo
	lookupMu sync.Mutex
	lookups  []tenant.Scope
}

func (r *lookupScopeRepo) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	r.lookupMu.Lock()
	r.lookups = append(r.lookups, tenant.FromContext(ctx))
	r.lookupMu.Unlock()
	return r.memoryRepo.GetWorkflow(ctx, id)
}

// The user who caused an event is trigger data. The queued run looks its
// workflow up with no user in scope (the actor's private-workflow visibility
// must not hide somebody else's workflow from its own trigger) and acts as the
// workflow owner.
func TestQueuedERPTriggerRunsAsTheOwnerNotTheActor(t *testing.T) {
	executor := &scriptedExecutor{}
	_, base := newRunService(executor)
	repo := &lookupScopeRepo{memoryRepo: base}
	svc := New(Config{Repo: repo, Exec: executor, EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} }})

	queueSale(t, svc, queuedSaleKey)
	if err := svc.runQueuedERPTrigger(context.Background(), claimQueued(t, repo)); err != nil {
		t.Fatalf("runQueuedERPTrigger: %v", err)
	}

	if len(repo.lookups) != 1 || repo.lookups[0].UserID != "" ||
		repo.lookups[0].TenantID != runTenant || repo.lookups[0].CompanyID != runCompany {
		t.Fatalf("workflow lookups = %+v, want one under the event's tenant and company with no user", repo.lookups)
	}
	runCtx := executor.ctx(0)
	if scope := tenant.FromContext(runCtx); scope.UserID != "" || scope.Role != "" || nodes.ActingUser(runCtx) != runOwner {
		t.Fatalf("run scope = %+v acting user = %q, want no user in scope and the owner acting", scope, nodes.ActingUser(runCtx))
	}
	if got := executor.env(0).ERPTrigger; got == nil || got.ActorID != "cashier-7" {
		t.Fatalf("trigger = %+v, want the actor delivered as trigger data", got)
	}
}

// Delivery only commits the queue row. A workflow that cannot run when a
// worker reaches the row fails that run, visibly; it must not fail the
// delivery, which would hold back every other workflow the event triggers.
func TestQueuedRunThatCannotStartFailsItsRowNotTheDelivery(t *testing.T) {
	cases := []struct {
		name      string
		change    func(repo *memoryRepo)
		wantError string
	}{
		{"workflow deleted", func(repo *memoryRepo) { delete(repo.workflows, "wf-1") }, errMemoryNotFound.Error()},
		{"workflow disabled", func(repo *memoryRepo) { repo.workflows["wf-1"].Enabled = false }, "workflow is disabled"},
		{"workflow without an owner", func(repo *memoryRepo) { repo.workflows["wf-1"].CreatedBy = "" }, "it has no owner"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executor := &scriptedExecutor{}
			svc, repo := newRunService(executor)
			tc.change(repo)

			id := queueSale(t, svc, queuedSaleKey)
			if err := svc.runQueuedERPTrigger(context.Background(), claimQueued(t, repo)); err == nil {
				t.Fatal("a run that could not start reported no error to the worker")
			}
			stored := repo.stored(id)
			if stored.Status != wftypes.StatusError || !strings.Contains(stored.Error, tc.wantError) || stored.EndedAt == nil {
				t.Fatalf("stored = status %q error %q ended %v, want a failed run saying %q", stored.Status, stored.Error, stored.EndedAt, tc.wantError)
			}
			if executor.calls() != 0 || stored.DeduplicationKey != queuedSaleKey {
				t.Fatalf("calls=%d key=%q, want nothing executed and the row still holding its key", executor.calls(), stored.DeduplicationKey)
			}
		})
	}
}

// A queued run a user cancels after a worker claimed it, but before its graph
// started, must not run: the claim happened in another statement, so the run
// checks its row once more as it starts.
func TestQueuedRunCancelledAfterItsClaimDoesNotRun(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	id := queueSale(t, svc, queuedSaleKey)
	row := claimQueued(t, repo)
	if !repo.cancelExecution(id) {
		t.Fatal("the claimed run was not running when cancelled")
	}
	if err := svc.runQueuedERPTrigger(context.Background(), row); err != nil {
		t.Fatalf("runQueuedERPTrigger: %v", err)
	}
	if stored := repo.stored(id); executor.calls() != 0 || stored.Status != wftypes.StatusCancelled {
		t.Fatalf("calls=%d status=%q, want the cancelled run left alone", executor.calls(), stored.Status)
	}
}

// A queued run waits in submitted until a worker is free, across a restart if
// need be. The stale-run reaper fails any other run that is silent that long
// and releases its key, and a redelivery reclaims a silent reservation; either
// would lose or duplicate a queued event.
func TestStaleRunReaperAndReclaimLeaveTheEventQueueAlone(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	id := queueSale(t, svc, queuedSaleKey)
	longAgo := time.Now().Add(-(runTimeout() + 2*runOverrunGrace))
	backdate := func() {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		repo.executions[id].CreatedAt, repo.executions[id].UpdatedAt = longAgo, longAgo
	}
	backdate()

	if failed := svc.sweepStaleRuns(context.Background()); failed != 0 {
		t.Fatalf("the reaper failed %d queued runs", failed)
	}
	// A start of another path that names the queued run's key is answered with
	// the queued run; it does not take the row over.
	holder, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{Parameters: map[string]any{idempotencyParam: queuedSaleKey}})
	if err != nil || holder.ID != id || executor.calls() != 0 {
		t.Fatalf("keyed start = %+v, %v, calls=%d, want the queued run returned untouched", holder, err, executor.calls())
	}
	if waiting := repo.stored(id); waiting.Status != wftypes.StatusSubmitted || waiting.DeduplicationKey != queuedSaleKey || !waiting.Input.Queued() {
		t.Fatalf("queued run after the sweep and the keyed start = %+v, want it still waiting under its key", waiting)
	}

	// Claimed, and then silent for longer than a reservation may be: still
	// the queue's to recover (MarkInterruptedEventTriggers), with its key.
	row := claimQueued(t, repo)
	backdate()
	if failed := svc.sweepStaleRuns(context.Background()); failed != 0 {
		t.Fatalf("the reaper failed %d runs the queue had claimed", failed)
	}
	if err := svc.runQueuedERPTrigger(context.Background(), row); err != nil {
		t.Fatalf("runQueuedERPTrigger: %v", err)
	}
	if done := repo.stored(id); executor.calls() != 1 || done.Status != wftypes.StatusCompleted || done.DeduplicationKey != queuedSaleKey {
		t.Fatalf("calls=%d stored=%+v, want the queued event run exactly once", executor.calls(), done)
	}
}

// Shutdown interrupts a queued run like any other, but the row keeps its key:
// the outbox acknowledged the event when the row was committed, so nothing
// redelivers it, and a graph that may have written before it was stopped is
// replayed only by a manual retry, which queues a new row.
func TestQueuedRunInterruptedByShutdownKeepsItsKeyAndIsRetriedByHand(t *testing.T) {
	started := make(chan struct{}, 1)
	svc, repo := newRunService(&scriptedExecutor{run: blockUntilCancelled(started)})
	id := queueSale(t, svc, queuedSaleKey)
	row := claimQueued(t, repo)
	finished := make(chan error, 1)
	go func() { finished <- svc.runQueuedERPTrigger(context.Background(), row) }()
	<-started

	if n := svc.InterruptRuns(); n != 1 {
		t.Fatalf("InterruptRuns = %d, want the queued run among the runs shutdown stops", n)
	}
	if err := <-finished; err != nil {
		t.Fatalf("runQueuedERPTrigger: %v", err)
	}
	interrupted := repo.stored(id)
	if interrupted.Status != wftypes.StatusError || interrupted.Error != wftypes.ErrorRunInterrupted || len(interrupted.NodeExecutions) != 1 {
		t.Fatalf("interrupted run = status %q error %q nodes %d, want an interrupted error with its node results",
			interrupted.Status, interrupted.Error, len(interrupted.NodeExecutions))
	}
	if interrupted.DeduplicationKey != queuedSaleKey {
		t.Fatalf("interrupted queued run holds key %q, want %q", interrupted.DeduplicationKey, queuedSaleKey)
	}

	// The server comes back. A repeated delivery of the event finds the row
	// and does not run the graph a second time.
	executor := &scriptedExecutor{}
	restarted := runServiceOver(repo, executor)
	queueSale(t, restarted, queuedSaleKey)
	if again, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(context.Background()), maxTenantConcurrentRuns); err != nil || again != nil {
		t.Fatalf("repeated delivery queued the interrupted event again: %v, %v", again, err)
	}

	retry, err := restarted.RetryExecution(userCtx(), id, wftypes.RetryExecutionRequest{})
	if err != nil || retry.ID == id || retry.RetryOf != id || retry.Status != wftypes.StatusSubmitted || retry.StartedBy != "u1" {
		t.Fatalf("retry = %+v, %v, want a new queued run linked to the original, started by the user", retry, err)
	}
	if err := restarted.runQueuedERPTrigger(context.Background(), claimQueued(t, repo)); err != nil {
		t.Fatalf("run the retry: %v", err)
	}
	if got := executor.env(0).ERPTrigger; executor.calls() != 1 || got == nil || got.EntityID != "s-1" {
		t.Fatalf("calls=%d trigger=%+v, want the stored event replayed once", executor.calls(), got)
	}
	// The retry is the workflow's run, like the original: it acts as the
	// owner, not with the permissions of whoever pressed Retry.
	runCtx := executor.ctx(0)
	if scope := tenant.FromContext(runCtx); scope.UserID != "" || scope.Role != "" || nodes.ActingUser(runCtx) != runOwner {
		t.Fatalf("retry scope = %+v acting user = %q, want the owner acting", scope, nodes.ActingUser(runCtx))
	}
	if done := repo.stored(retry.ID); done.Status != wftypes.StatusCompleted || done.Mode != wftypes.ExecutionModeRetry {
		t.Fatalf("retried run = status %q mode %q", done.Status, done.Mode)
	}
}

// Stopping the worker ends its wait, not the run: the run is detached from the
// worker and tracked by the service, whose shutdown drains or interrupts it
// and records the outcome. A worker that waited would spend the module's
// shutdown budget before the service got to do either.
func TestEventTriggerWorkerStopLeavesARunInFlightToTheService(t *testing.T) {
	started := make(chan struct{}, 1)
	svc, repo := newRunService(&scriptedExecutor{run: blockUntilCancelled(started)})
	worker := NewEventTriggerWorker(svc)
	worker.Start(context.Background())
	id := queueSale(t, svc, queuedSaleKey)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker did not run the queued event")
	}

	stopped := make(chan struct{})
	go func() {
		worker.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop waited for the run in flight")
	}
	if running := repo.stored(id); running.Status != wftypes.StatusExecuting {
		t.Fatalf("run after the worker stopped = status %q, want it still executing", running.Status)
	}

	svc.InterruptRuns()
	waitForRuns(t, svc)
	if final := repo.stored(id); final.Status != wftypes.StatusError || final.Error != wftypes.ErrorRunInterrupted {
		t.Fatalf("run after shutdown = status %q error %q, want it recorded as interrupted", final.Status, final.Error)
	}
}
