package workflowsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The ERP event trigger queue is how an event-triggered run starts. Delivery
// (QueueERPTrigger) only commits the run's row, submitted, with the event in
// its input; EventTriggerWorker claims rows and runs them through the same
// execute as every other run. The queue owns its rows end to end:
//
//   - Idempotency: the row id is derived from the event's deduplication key.
//     A repeated delivery finds that row and leaves it alone, whatever became
//     of the run; the row never gives up its key.
//   - Recovery: a submitted row waits for a worker for as long as it takes and
//     survives a restart. A run whose worker disappeared is marked failed by
//     the worker's recovery loop and is replayed only by a manual retry, which
//     queues a new row. The stale-run reaper and the reclaim of dead
//     reservations (run_reaper.go, claimExecution) never touch queue rows.

// QueueERPTrigger commits the event payload before its outbox subscriber can
// acknowledge delivery. A repeated delivery finds the same execution row.
func (s *Service) QueueERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, origin events.WorkflowOrigin, deduplicationKey string) error {
	_, err := s.queueERPTrigger(ctx, workflowID, trigger, origin, deduplicationKey, "")
	return err
}

// queueERPTrigger inserts the queue row of one event for one workflow. The
// workflow itself is read when a worker claims the row, so a workflow that was
// disabled, deleted or left without an owner in the meantime fails its run
// instead of the delivery.
func (s *Service) queueERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, origin events.WorkflowOrigin, deduplicationKey, retryOf string) (*wftypes.WorkflowExecution, error) {
	if err := validateWorkflowID(workflowID); err != nil {
		return nil, err
	}
	if deduplicationKey == "" {
		return nil, errors.New("event trigger requires a deduplication key")
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return nil, errors.New("event trigger requires a tenant")
	}
	if trigger.TenantID != scope.TenantID || trigger.CompanyID != scope.CompanyID || trigger.EventType == "" {
		return nil, errors.New("event trigger scope or event type is invalid")
	}
	if origin.WorkflowID != workflowID || origin.Depth <= 0 {
		return nil, errors.New("event trigger workflow origin is invalid")
	}
	payload, err := json.Marshal(trigger)
	if err != nil {
		return nil, fmt.Errorf("encode ERP event trigger: %w", err)
	}
	input := &wftypes.RunInput{
		TriggerKind:  wftypes.TriggerKindERPEvent,
		EventTrigger: payload,
		EventOrigin:  &wftypes.EventOrigin{WorkflowID: origin.WorkflowID, Depth: origin.Depth},
	}
	mode := wftypes.ExecutionModeEvent
	if retryOf != "" {
		// A retry is queued by the signed-in user who asked for it.
		mode = wftypes.ExecutionModeRetry
		input.StartedBy = scope.UserID
	}
	now := time.Now()
	run := &wftypes.WorkflowExecution{
		ID:               idempotentExecutionID(scope.TenantID, scope.CompanyID, deduplicationKey),
		WorkflowID:       workflowID,
		Status:           wftypes.StatusSubmitted,
		NodeExecutions:   []wftypes.NodeExecution{},
		RuntimeVersion:   wfexec.RuntimeVersion,
		Mode:             mode,
		RetryOf:          retryOf,
		DeduplicationKey: deduplicationKey,
		Input:            input,
		TenantID:         scope.TenantID,
		CompanyID:        scope.CompanyID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	run.EntityType, run.EntityID = erpTriggerEntity(trigger)
	err = s.repo().CreateExecution(ctx, run)
	if errors.Is(err, wftypes.ErrExecutionExists) {
		existing, err := s.repo().GetReservedExecution(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		if existing.WorkflowID != workflowID || existing.DeduplicationKey != deduplicationKey {
			return nil, apperr.Conflict("event trigger deduplication key conflicts with another execution")
		}
		exposeRunInput(existing)
		return existing, nil
	}
	if err != nil {
		return nil, err
	}
	exposeRunInput(run)
	return run, nil
}

// RecordSkippedERPTrigger stores the trace of an event that matched the
// workflow's trigger but was not allowed to start a run (the chain of
// event-triggered runs behind it reached its limit): a skipped execution of
// the workflow, in event mode, with the event as its trigger and the reason in
// its error. The row takes the event's deduplication id, so a redelivery of
// the event finds it and records nothing twice.
func (s *Service) RecordSkippedERPTrigger(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData, deduplicationKey, reason string) error {
	if err := validateWorkflowID(workflowID); err != nil {
		return err
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || deduplicationKey == "" {
		return errors.New("skipped event trigger requires a tenant and a deduplication key")
	}
	wf, err := s.repo().GetWorkflow(ctx, workflowID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(trigger)
	if err != nil {
		return fmt.Errorf("encode ERP event trigger: %w", err)
	}
	input := &wftypes.RunInput{TriggerKind: wftypes.TriggerKindERPEvent, EventTrigger: payload}
	id := idempotentExecutionID(scope.TenantID, scope.CompanyID, deduplicationKey)
	if err := s.recordSkippedRun(ctx, wf, id, wftypes.ExecutionModeEvent, deduplicationKey, reason, input); err != nil {
		return err
	}
	return nil
}

func decodeERPEventTrigger(run *wftypes.WorkflowExecution) (nodes.ERPTriggerData, events.WorkflowOrigin, error) {
	if !run.Input.Queued() {
		return nodes.ERPTriggerData{}, events.WorkflowOrigin{}, errors.New("queued execution has no ERP event trigger")
	}
	var trigger nodes.ERPTriggerData
	if err := json.Unmarshal(run.Input.EventTrigger, &trigger); err != nil {
		return nodes.ERPTriggerData{}, events.WorkflowOrigin{}, fmt.Errorf("decode queued ERP trigger: %w", err)
	}
	if trigger.TenantID != run.TenantID || trigger.CompanyID != run.CompanyID || trigger.EventType == "" {
		return nodes.ERPTriggerData{}, events.WorkflowOrigin{}, errors.New("queued ERP trigger scope or event type is invalid")
	}
	stored := run.Input.EventOrigin
	if stored == nil || stored.WorkflowID != run.WorkflowID || stored.Depth <= 0 {
		return nodes.ERPTriggerData{}, events.WorkflowOrigin{}, errors.New("queued ERP trigger origin is invalid")
	}
	return trigger, events.WorkflowOrigin{WorkflowID: stored.WorkflowID, Depth: stored.Depth}, nil
}

// runQueuedERPTrigger runs a queue row a worker has claimed and waits for it
// for as long as ctx lives. The run does not depend on ctx: when the worker
// stops, the run carries on under the service, which drains or interrupts it
// at shutdown like any other run.
func (s *Service) runQueuedERPTrigger(ctx context.Context, row *wftypes.WorkflowExecution) error {
	run, err := s.claimedRun(ctx, row)
	if err != nil {
		return s.failQueuedERPTrigger(ctx, row, err)
	}
	_, err = s.executeAndWait(ctx, run)
	return err
}

// claimedRun builds the run of a claimed queue row from the workflow as it is
// now. The run's scope carries no user: the event's actor is trigger data, and
// making them the scope user would apply their private-workflow visibility to
// the lookup of someone else's workflow. The run acts as the workflow owner.
func (s *Service) claimedRun(ctx context.Context, row *wftypes.WorkflowExecution) (*reservedRun, error) {
	trigger, origin, err := decodeERPEventTrigger(row)
	if err != nil {
		return nil, err
	}
	base := queuedRunContext(ctx, row)
	base = events.WithWorkflowOrigin(base, origin)
	loadCtx, cancel := context.WithTimeout(base, runPersistTimeout)
	defer cancel()
	wf, err := s.repo().GetWorkflow(loadCtx, row.WorkflowID)
	if err != nil {
		return nil, err
	}
	if !wf.Enabled {
		return nil, errors.New("workflow is disabled")
	}
	wf, err = s.resolveExecutionWorkflow(loadCtx, wf, row.Mode)
	if err != nil {
		return nil, err
	}
	if err := runnable(wf); err != nil {
		return nil, err
	}
	base, actingAs, err := actAs(base, wf)
	if err != nil {
		return nil, err
	}
	env := s.cfg.EnvForContext(base)
	env.ERPTrigger = &trigger
	env.Parameters = mergeParameters(env.Parameters, map[string]any{idempotencyParam: row.DeduplicationKey})

	// The record of the run: the row as queued plus what is only known once
	// the workflow is read. The definition is stored with the outcome; the
	// principal is on the returned record only, because input_params is
	// written once, at delivery.
	exec := *row
	input := *row.Input
	input.ActingAs = actingAs
	graph := wf.Graph()
	exec.Input = &input
	exec.WorkflowName = wf.Name
	exec.Definition = &graph
	exec.WorkflowVersion = workflowVersion(wf)
	exposeRunInput(&exec)
	return &reservedRun{wf: wf, exec: &exec, env: env, base: base, queued: true}, nil
}

// queuedRunContext is the context a claimed queue row runs and is recorded
// under: the row's tenant and company, detached from the worker's cancellation.
func queuedRunContext(ctx context.Context, row *wftypes.WorkflowExecution) context.Context {
	scope := tenant.Scope{TenantID: row.TenantID, CompanyID: row.CompanyID}
	return detachedRunContext(tenant.WithScope(ctx, scope), row.Mode)
}

// failQueuedERPTrigger records a claimed queue row that could not be run. Like
// any run that failed, it is announced to the workflow's watchers and raises
// workflow.run.failed: nobody was waiting for this run to tell them.
func (s *Service) failQueuedERPTrigger(ctx context.Context, row *wftypes.WorkflowExecution, cause error) error {
	run := &reservedRun{exec: row, base: queuedRunContext(ctx, row), queued: true}
	_, err := s.finishRun(run, nil, time.Now(), runFailure(cause.Error()), false)
	return errors.Join(cause, err)
}

const (
	eventTriggerWorkerCount    = 4
	eventTriggerPollInterval   = time.Second
	eventTriggerRecoveryPeriod = time.Minute
	// eventTriggerInterruptedTime is how long a claimed run may go without a
	// sign of life (its claim, then the heartbeats execute sends) before the
	// recovery loop declares its worker gone.
	eventTriggerInterruptedTime = 30 * time.Minute
)

// EventTriggerWorker runs persisted ERP event executions from every tenant.
type EventTriggerWorker struct {
	svc     *Service
	mu      sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	started bool
	stopped bool
}

func NewEventTriggerWorker(svc *Service) *EventTriggerWorker {
	return &EventTriggerWorker{svc: svc}
}

func (w *EventTriggerWorker) Start(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started || w.stopped {
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	w.cancel = cancel
	w.started = true
	for i := 0; i < eventTriggerWorkerCount; i++ {
		w.wg.Add(1)
		safe.Go(runCtx, "erp.workflow.event_trigger.work", w.work)
	}
	w.wg.Add(1)
	safe.Go(runCtx, "erp.workflow.event_trigger.recover", w.recoverInterrupted)
}

func (w *EventTriggerWorker) work(ctx context.Context) {
	defer w.wg.Done()
	ticker := time.NewTicker(eventTriggerPollInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		run, err := w.svc.repo().ClaimEventTriggerExecution(tenant.BypassContext(ctx), maxTenantConcurrentRuns)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "workflow.event_trigger.claim_failed", logging.ErrorAttr(err))
		} else if run != nil {
			w.execute(ctx, run)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *EventTriggerWorker) execute(ctx context.Context, run *wftypes.WorkflowExecution) {
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("event trigger worker panicked: %v", r)
			logging.InfraEvent(ctx, slog.LevelError, "workflow.event_trigger.panic", logging.ErrorAttr(err))
			_ = w.svc.failQueuedERPTrigger(ctx, run, err)
		}
	}()
	err := w.svc.runQueuedERPTrigger(ctx, run)
	if err != nil && ctx.Err() != nil && errors.Is(err, context.Canceled) {
		// The worker stopped waiting; the run carries on under the service.
		return
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.event_trigger.run_failed",
			logging.ErrorAttr(err), slog.String("execution_id", run.ID))
	}
}

func (w *EventTriggerWorker) recoverInterrupted(ctx context.Context) {
	defer w.wg.Done()
	ticker := time.NewTicker(eventTriggerRecoveryPeriod)
	defer ticker.Stop()
	for {
		count, err := w.svc.repo().MarkInterruptedEventTriggers(
			tenant.BypassContext(ctx), time.Now().Add(-eventTriggerInterruptedTime))
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "workflow.event_trigger.recovery_failed", logging.ErrorAttr(err))
		} else if count > 0 {
			logging.InfraEvent(ctx, slog.LevelWarn, "workflow.event_trigger.interrupted",
				slog.Int64("count", count))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *EventTriggerWorker) Stop() {
	w.mu.Lock()
	if !w.started || w.stopped {
		w.mu.Unlock()
		return
	}
	w.stopped = true
	cancel := w.cancel
	w.mu.Unlock()
	cancel()
	done := make(chan struct{})
	safe.GoFunc("erp.workflow.event_trigger.stop_wait", func() {
		defer close(done)
		w.wg.Wait()
	})
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		logging.InfraEvent(logging.RootContext("workflow", "event_trigger_worker"),
			slog.LevelWarn, "workflow.event_trigger.stop_timeout")
	}
}
