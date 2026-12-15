package workflow

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// shutdownRunRepo is the persistence a run needs, holding the one execution
// the test starts. Any other repository call is a nil-interface panic.
type shutdownRunRepo struct {
	workflowsvc.Repository
	wf   wftypes.Workflow
	mu   sync.Mutex
	exec *wftypes.WorkflowExecution
}

func (r *shutdownRunRepo) ListWorkflows(context.Context, int, int) ([]wftypes.Workflow, error) {
	return []wftypes.Workflow{r.wf}, nil
}

func (r *shutdownRunRepo) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	wf := r.wf
	return &wf, nil
}

func (r *shutdownRunRepo) CreateExecution(_ context.Context, e *wftypes.WorkflowExecution) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := *e
	r.exec = &stored
	return nil
}

// ClaimEventTriggerExecution hands the queued run to the event-run worker once.
func (r *shutdownRunRepo) CountExecutingRuns(context.Context, string) (int, error) { return 0, nil }

func (r *shutdownRunRepo) ClaimEventTriggerExecution(context.Context, int) (*wftypes.WorkflowExecution, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.exec == nil || r.exec.Status != wftypes.StatusSubmitted || !r.exec.Input.Queued() {
		return nil, nil
	}
	now := time.Now()
	r.exec.Status = wftypes.StatusExecuting
	r.exec.StartedAt = &now
	claimed := *r.exec
	return &claimed, nil
}

func (r *shutdownRunRepo) MarkInterruptedEventTriggers(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (r *shutdownRunRepo) TouchExecution(context.Context, string) (bool, error) { return true, nil }

func (r *shutdownRunRepo) SaveExecutionProgress(context.Context, string, []wftypes.NodeExecution) (bool, error) {
	return true, nil
}

func (r *shutdownRunRepo) UpdateExecution(_ context.Context, e *wftypes.WorkflowExecution) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exec.Status, r.exec.Error = e.Status, e.Error
	return nil
}

func (r *shutdownRunRepo) ReleaseExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	if err := r.UpdateExecution(ctx, e); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exec.DeduplicationKey = ""
	return nil
}

func (r *shutdownRunRepo) stored() wftypes.WorkflowExecution {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.exec == nil {
		return wftypes.WorkflowExecution{}
	}
	return *r.exec
}

// shutdownTriggers serves the one workflow's trigger; runs are queued by the
// service as in production.
type shutdownTriggers struct{ *Service }

func (shutdownTriggers) ListEventTriggers(context.Context) ([]workflowtriggers.EventTrigger, error) {
	return []workflowtriggers.EventTrigger{{WorkflowID: "wf-1", EventName: "sale.created"}}, nil
}

func (shutdownTriggers) WorkflowsVersion(context.Context) (string, error) { return "v1", nil }

func (shutdownTriggers) TriggerNames(context.Context, string) (workflowtriggers.TriggerNames, error) {
	return workflowtriggers.TriggerNames{}, nil
}

// longRunExecutor is a graph that only ends when its run is cancelled.
type longRunExecutor struct {
	workflowsvc.GraphExecutor
	started chan struct{}
}

func (e longRunExecutor) ExecuteWithEnv(ctx context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
	close(e.started)
	<-ctx.Done()
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCancelled}, nil
}

func (longRunExecutor) BaseEnv() nodes.Env { return nodes.Env{} }

// Runs are detached from the scheduler and the event-run worker that start
// them. A stop that keeps waiting for such a run, ten seconds each, spends the
// module's shutdown budget before it reaches the service that drains and
// interrupts runs: with the default 20 s budget an event-triggered and a
// scheduled run in flight at a deploy used all of it, and the runs were left
// "executing" for the next process to find. Stopping ends only the wait, so
// the budget goes to draining the run and, when it does not finish, to
// recording it as interrupted.
//
// The run here is delivered the way production delivers it: the listener
// queues it and the worker claims and runs it. An interrupted queued run keeps
// its idempotency key, because nothing redelivers an event the outbox already
// handed over; it is replayed by a manual retry (the release of the key for
// the other start paths is covered in service/workflow).
func TestWorkflowModuleShutdown_InterruptsARunInFlightWithinItsBudget(t *testing.T) {
	const tenantID, companyID = "11111111-1111-4111-8111-111111111111", "company-1"
	repo := &shutdownRunRepo{wf: wftypes.Workflow{
		ID: "wf-1", Name: "Sale follow-up", Enabled: true, CreatedBy: "owner-1", TenantID: tenantID, CompanyID: companyID,
		Nodes: []wftypes.Node{{ID: "n1", Type: "receive-erp-event", Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}}}},
	}}
	executor := longRunExecutor{started: make(chan struct{})}
	s := newUnitService()
	s.workflowSvcOnce.Do(func() {
		s.workflowSvcCache = workflowsvc.New(workflowsvc.Config{
			Repo: repo, Exec: executor, AsyncWg: &s.asyncWg, Cancels: &s.cancels,
			EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} },
		})
	})
	bus := events.NewBus()
	listener := workflowtriggers.NewEventListener(shutdownTriggers{Service: s}, bus).
		WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
	worker := workflowsvc.NewEventTriggerWorker(s.workflowSvc())
	module := &WorkflowModule{svc: s, runtime: &Runtime{Scheduler: NewScheduler(s), EventListener: listener, EventWorker: worker, svc: s}}
	worker.Start(context.Background())
	listener.Start(context.Background())

	bus.Publish(context.Background(), events.Event{
		Type: events.SaleCreated, TenantID: tenantID, CompanyID: companyID, EntityID: "s-1", Timestamp: time.Now(),
	})
	select {
	case <-executor.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the event did not start a run")
	}
	if held := repo.stored().DeduplicationKey; held == "" {
		t.Fatal("an event-triggered run must hold an idempotency key while it runs")
	}

	const budget = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	start := time.Now()
	if err := module.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	// A stop that waits for the run takes 10 s here.
	if elapsed := time.Since(start); elapsed >= budget {
		t.Fatalf("Shutdown took %v with a %v budget: the stops waited for the detached run", elapsed, budget)
	}
	run := repo.stored()
	if run.Status != wftypes.StatusError || run.Error != wftypes.ErrorRunInterrupted {
		t.Fatalf("run after shutdown = status %q error %q, want it recorded as interrupted before Shutdown returns", run.Status, run.Error)
	}
	if run.DeduplicationKey == "" {
		t.Fatal("the interrupted queued run gave up its idempotency key: a repeated delivery could not find it")
	}
}
