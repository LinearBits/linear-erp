package workflowsvc

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type queuedTriggerExecutor struct {
	stubGraphExecutor
	mu      sync.Mutex
	calls   int
	trigger *nodes.ERPTriggerData
	origin  events.WorkflowOrigin
}

func (e *queuedTriggerExecutor) ExecuteWithEnv(ctx context.Context, _ *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	e.trigger = env.ERPTrigger
	e.origin, _ = events.WorkflowOriginFromContext(ctx)
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
}

func TestQueuedERPTriggerSurvivesDeliveryAndRunsOnce(t *testing.T) {
	repo := newMemoryRepo()
	wfID := uuid.NewString()
	repo.workflows[wfID] = &wftypes.Workflow{ID: wfID, Enabled: true, CreatedBy: "owner-1"}
	executor := &queuedTriggerExecutor{}
	svc := New(Config{Repo: repo, Exec: executor, EnvForContext: func(context.Context) nodes.Env { return nodes.Env{} }})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "company-1"})
	trigger := nodes.ERPTriggerData{
		EventType: string(events.OrderCreated), TenantID: tenant.FromContext(ctx).TenantID,
		CompanyID: "company-1", ActorID: "actor-1", EntityID: "order-1",
		Payload: map[string]any{"amount": 42}, Timestamp: "2026-10-05T12:00:00Z",
	}
	origin := events.WorkflowOrigin{WorkflowID: wfID, Depth: 2}
	for i := 0; i < 2; i++ {
		if err := svc.QueueERPTrigger(ctx, wfID, trigger, origin, "event-1"); err != nil {
			t.Fatal(err)
		}
	}
	if executor.calls != 0 || len(repo.executions) != 1 {
		t.Fatalf("delivery ran graph or duplicated rows: calls=%d rows=%d", executor.calls, len(repo.executions))
	}
	for _, row := range repo.executions {
		if row.Status != wftypes.StatusSubmitted {
			t.Fatalf("queued status = %s", row.Status)
		}
		if row.EntityType != "PurchaseOrder" || row.EntityID != "order-1" {
			t.Fatalf("queued run is about %q %q, want the event's purchase order", row.EntityType, row.EntityID)
		}
		// The row goes through the input_params column and back.
		data, err := json.Marshal(row.Input)
		if err != nil {
			t.Fatal(err)
		}
		var columns map[string]json.RawMessage
		if err := json.Unmarshal(data, &columns); err != nil {
			t.Fatal(err)
		}
		if _, marked := columns[wftypes.EventTriggerInputKey]; !marked {
			t.Fatalf("stored input %s lacks the key the queue claims rows by", data)
		}
		if _, stamped := columns[events.WorkflowOriginPayloadKey]; !stamped {
			t.Fatalf("stored input %s lacks the workflow origin", data)
		}
		row.Input = nil
		if err := json.Unmarshal(data, &row.Input); err != nil {
			t.Fatal(err)
		}
	}
	run, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
	if err != nil || run == nil {
		t.Fatalf("claim = %v, %v", run, err)
	}
	if err := svc.runQueuedERPTrigger(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if next, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns); err != nil || next != nil {
		t.Fatalf("completed run claimed again: %v, %v", next, err)
	}
	stored, err := repo.GetExecution(ctx, run.ID)
	if err != nil || stored.Status != wftypes.StatusCompleted {
		t.Fatalf("stored execution = %v, %v", stored, err)
	}
	if executor.calls != 1 || executor.trigger == nil || executor.trigger.EntityID != "order-1" ||
		executor.origin != origin {
		t.Fatalf("recovered trigger = %+v, origin=%+v, calls=%d", executor.trigger, executor.origin, executor.calls)
	}
	// A queued run is recorded like every other run.
	if stored.Mode != wftypes.ExecutionModeEvent || stored.RuntimeVersion == "" || stored.Definition == nil ||
		stored.StartedAt == nil || stored.EndedAt == nil || stored.DeduplicationKey != "event-1" {
		t.Fatalf("run record = %+v, want mode, runtime version, definition, timestamps and its key", stored)
	}
	// A delivery repeated after the run finished finds its row and queues nothing.
	if err := svc.QueueERPTrigger(ctx, wfID, trigger, origin, "event-1"); err != nil {
		t.Fatal(err)
	}
	if next, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns); err != nil || next != nil || len(repo.executions) != 1 {
		t.Fatalf("repeated delivery queued a run: %v, %v, rows=%d", next, err, len(repo.executions))
	}
}

func TestInterruptedERPTriggerRequiresReview(t *testing.T) {
	repo := newMemoryRepo()
	run := &wftypes.WorkflowExecution{
		ID: "run-1", Status: wftypes.StatusExecuting,
		Input:     &wftypes.RunInput{EventTrigger: json.RawMessage(`{"EventType":"order.created"}`)},
		UpdatedAt: time.Now().Add(-time.Hour),
	}
	repo.executions[run.ID] = run
	count, err := repo.MarkInterruptedEventTriggers(context.Background(), time.Now().Add(-30*time.Minute))
	if err != nil || count != 1 || run.Status != wftypes.StatusError {
		t.Fatalf("interrupted run = count %d, status %s, err %v", count, run.Status, err)
	}
	if next, err := repo.ClaimEventTriggerExecution(context.Background(), maxTenantConcurrentRuns); err != nil || next != nil {
		t.Fatalf("interrupted run replayed: %v, %v", next, err)
	}
}

func TestQueueERPTriggerRejectsScopeMismatch(t *testing.T) {
	repo := newMemoryRepo()
	svc := New(Config{Repo: repo})
	wfID := uuid.NewString()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "company-1"})
	trigger := nodes.ERPTriggerData{EventType: string(events.OrderCreated), TenantID: tenant.FromContext(ctx).TenantID, CompanyID: "other-company"}
	err := svc.QueueERPTrigger(ctx, wfID, trigger, events.WorkflowOrigin{WorkflowID: wfID, Depth: 1}, "event-1")
	if err == nil || len(repo.executions) != 0 {
		t.Fatalf("mismatched scope queued execution: err=%v rows=%d", err, len(repo.executions))
	}
}

func TestRetryERPTriggerKeepsEventPayload(t *testing.T) {
	repo := newMemoryRepo()
	wfID := uuid.NewString()
	repo.workflows[wfID] = &wftypes.Workflow{ID: wfID, Enabled: true, CreatedBy: "owner-1"}
	executor := &queuedTriggerExecutor{}
	svc := New(Config{Repo: repo, Exec: executor})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "company-1"})
	trigger := nodes.ERPTriggerData{
		EventType: string(events.OrderCreated), TenantID: tenant.FromContext(ctx).TenantID,
		CompanyID: "company-1", EntityID: "order-1", Payload: map[string]any{"amount": 42},
	}
	origin := events.WorkflowOrigin{WorkflowID: wfID, Depth: 1}
	if err := svc.QueueERPTrigger(ctx, wfID, trigger, origin, "event-1"); err != nil {
		t.Fatal(err)
	}
	var originalID string
	for id, run := range repo.executions {
		originalID = id
		run.Status = wftypes.StatusError
	}
	retry, err := svc.RetryExecution(ctx, originalID, wftypes.RetryExecutionRequest{})
	if err != nil || retry.RetryOf != originalID || retry.Status != wftypes.StatusSubmitted {
		t.Fatalf("event retry = %v, %v", retry, err)
	}
	if retry.Mode != wftypes.ExecutionModeRetry || retry.TriggerKind != wftypes.TriggerKindERPEvent {
		t.Fatalf("event retry = mode %q kind %q, want a retry of an ERP event", retry.Mode, retry.TriggerKind)
	}
	run, err := repo.ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
	if err != nil || run == nil || run.ID != retry.ID {
		t.Fatalf("retry claim = %v, %v", run, err)
	}
	if err := svc.runQueuedERPTrigger(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if executor.calls != 1 || executor.trigger == nil || executor.trigger.EntityID != trigger.EntityID {
		t.Fatalf("retried trigger = %+v, calls=%d", executor.trigger, executor.calls)
	}
}

func TestEventTriggerWorkerResumesSubmittedRun(t *testing.T) {
	repo := newMemoryRepo()
	wfID := uuid.NewString()
	repo.workflows[wfID] = &wftypes.Workflow{ID: wfID, Enabled: true, CreatedBy: "owner-1"}
	executor := &queuedTriggerExecutor{}
	svc := New(Config{Repo: repo, Exec: executor})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: "company-1"})
	trigger := nodes.ERPTriggerData{
		EventType: string(events.OrderCreated), TenantID: tenant.FromContext(ctx).TenantID,
		CompanyID: "company-1", EntityID: "order-1",
	}
	if err := svc.QueueERPTrigger(ctx, wfID, trigger, events.WorkflowOrigin{WorkflowID: wfID, Depth: 1}, "event-1"); err != nil {
		t.Fatal(err)
	}
	worker := NewEventTriggerWorker(svc)
	worker.Start(context.Background())
	defer worker.Stop()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		repo.mu.Lock()
		var status string
		for _, run := range repo.executions {
			status = run.Status
		}
		repo.mu.Unlock()
		if status == wftypes.StatusCompleted {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("submitted event trigger was not recovered by worker")
}
