package workflowsvc

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RetriesOf mirrors repository.WorkflowStore.RetriesOf.
func (m *memoryRepo) RetriesOf(ctx context.Context, workflowID, originalID string) (string, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	scope := tenant.FromContext(ctx)
	active, count := "", 0
	for _, e := range m.executions {
		if e.TenantID != scope.TenantID || e.CompanyID != scope.CompanyID || e.WorkflowID != workflowID || e.RetryOf != originalID {
			continue
		}
		count++
		if runningStatus(e.Status) || e.Status == wftypes.StatusWaiting {
			active = e.ID
		}
	}
	return active, count, nil
}

// staleLedger answers RetriesOf as a request that read the ledger before a
// concurrent retry of the same run was stored would see it.
type staleLedger struct{ *memoryRepo }

func (staleLedger) RetriesOf(context.Context, string, string) (string, int, error) { return "", 0, nil }

func failedRun(t *testing.T, svc *Service) *wftypes.WorkflowExecution {
	t.Helper()
	original, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, svc)
	return original
}

func failingExecutor() *scriptedExecutor {
	return &scriptedExecutor{run: func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
		return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: "smtp down"}, nil
	}}
}

// A failed run is retried by one run at a time: a second retry while the
// first is in progress is refused and names it, so a double click (or two
// people) cannot repeat every side effect twice.
func TestRetryIsRefusedWhileARetryOfTheRunIsInProgress(t *testing.T) {
	executor := failingExecutor()
	svc, repo := newRunService(executor)
	original := failedRun(t, svc)

	started := make(chan struct{})
	release := make(chan struct{})
	executor.run = func(context.Context, *wftypes.Workflow, nodes.Env) (*wftypes.WorkflowExecution, error) {
		close(started)
		<-release
		return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: "smtp down"}, nil
	}
	first, err := svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	_, err = svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	close(release)
	waitForRuns(t, svc)
	var appErr *apperr.AppError
	if !apperr.IsConflict(err) || !asAppErr(err, &appErr) || appErr.Details.(map[string]any)["executionId"] != first.ID {
		t.Fatalf("second retry err = %v, want a conflict naming %s", err, first.ID)
	}
	if executor.calls() != 2 {
		t.Fatalf("executor calls = %d, want the original and one retry", executor.calls())
	}

	// Once that retry has ended, the run may be retried again.
	again, err := svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, svc)
	if again.ID == first.ID || repo.stored(again.ID).RetryOf != original.ID || executor.calls() != 3 {
		t.Fatalf("a retry after the first ended must be a new run of the original (calls %d)", executor.calls())
	}
}

// Two retries that both found none in progress claim the same place in the
// run's retries: the second is answered with the run the first started.
func TestConcurrentRetriesOfARunStartOneRun(t *testing.T) {
	executor := failingExecutor()
	svc, repo := newRunService(executor)
	original := failedRun(t, svc)
	svc.cfg.Repo = staleLedger{repo}

	first, err := svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.RetryExecution(userCtx(), original.ID, wftypes.RetryExecutionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	waitForRuns(t, svc)
	if second.ID != first.ID || executor.calls() != 2 {
		t.Fatalf("retries %s and %s, executor calls %d: want one retry run", first.ID, second.ID, executor.calls())
	}
}

func asAppErr(err error, target **apperr.AppError) bool {
	var appErr *apperr.AppError
	ok := errors.As(err, &appErr)
	*target = appErr
	return ok
}

// A run of the event queue is retried through the queue: the retry waits
// there, submitted, and a second retry meanwhile is refused.
func TestQueuedRetryIsRefusedWhileTheFirstIsQueued(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	trigger := *saleCreated()
	trigger.TenantID, trigger.CompanyID = runTenant, runCompany
	if err := svc.QueueERPTrigger(systemCtx(), "wf-1", trigger, events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}, "event-1"); err != nil {
		t.Fatal(err)
	}
	var originalID string
	for id, run := range repo.executions {
		originalID = id
		run.Status = wftypes.StatusError
	}
	first, err := svc.RetryExecution(userCtx(), originalID, wftypes.RetryExecutionRequest{})
	if err != nil || first.Status != wftypes.StatusSubmitted {
		t.Fatalf("first retry = %+v, %v", first, err)
	}
	if _, err := svc.RetryExecution(userCtx(), originalID, wftypes.RetryExecutionRequest{}); !apperr.IsConflict(err) {
		t.Fatalf("second retry err = %v, want conflict", err)
	}
	if len(repo.executions) != 2 {
		t.Fatalf("runs stored = %d, want the original and one retry", len(repo.executions))
	}
}
