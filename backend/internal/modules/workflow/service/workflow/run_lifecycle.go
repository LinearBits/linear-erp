package workflowsvc

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// defaultAsyncRuns caps concurrent background runs when the host supplies
	// no semaphore.
	defaultAsyncRuns = 50
	// maxTenantConcurrentRuns caps the runs one workspace may have executing
	// at once, so one tenant's burst (a bulk import firing an event per row, a
	// webhook storm) cannot occupy every worker and the whole async budget. A
	// start over the cap is refused with 429 and recorded as a skipped run;
	// queued event runs simply wait their turn (the queue claim applies the
	// same cap per tenant). A constant for now: Settings > Workflow is
	// company-scoped while the cap is per workspace, so it has no reader there.
	maxTenantConcurrentRuns = 10
	// runHeartbeatInterval is how often a running execution refreshes its
	// updated_at. The heartbeat is also how a run notices it was cancelled or
	// failed from another process.
	runHeartbeatInterval = 15 * time.Second
	// staleRunAfter is how long a run may go without a heartbeat before it is
	// considered dead: its process stopped without recording an outcome.
	staleRunAfter = 2 * time.Minute
	// runOverrunGrace is how far past the run timeout a run may still claim to
	// be running (a node that ignores cancellation) before it is failed anyway.
	runOverrunGrace = 5 * time.Minute
	// runPersistTimeout bounds each write of a run's outcome.
	runPersistTimeout = 30 * time.Second
	// idempotencyParam is the reserved run parameter carrying the trigger's
	// idempotency key. It selects the execution id and is not stored with the
	// run's parameters.
	idempotencyParam = wftypes.IdempotencyParam
)

// runTimeout is the wall-clock budget of one run, from the engine's run policy.
func runTimeout() time.Duration {
	return wftypes.DefaultRunPolicy().RunTimeout
}

// runState is the service's view of the runs it owns.
type runState struct {
	// stopping is set once shutdown starts interrupting runs: new runs are
	// refused and a run it stops is recorded as interrupted.
	stopping atomic.Bool
	// heartbeat overrides runHeartbeatInterval (tests).
	heartbeat time.Duration
	// updateInterval and progressSaveInterval override runUpdateInterval and
	// runProgressSaveInterval (tests).
	updateInterval       time.Duration
	progressSaveInterval time.Duration
}

func (s *Service) heartbeatInterval() time.Duration {
	if s.runs.heartbeat > 0 {
		return s.runs.heartbeat
	}
	return runHeartbeatInterval
}

// runRequest describes one run to start. Every start path a caller waits on
// or polls (manual, test, retry, schedule, webhook) goes through it so
// reservation, identity, timeout and persistence are the same for all of
// them. ERP events are delivered through the event trigger queue instead
// (event_trigger_queue.go): its rows are reserved at delivery, claimed by the
// queue worker and then run by the same execute.
type runRequest struct {
	workflowID string
	// mode is the run's start mode; empty derives it from the env's trigger.
	mode string
	// env builds the run's env. It is called once the workflow is known to
	// exist, so a bad request does not pay for loading secrets.
	env     func(ctx context.Context) (nodes.Env, error)
	retryOf string
	// fromTrigger marks a start through the trigger API, where a disabled
	// workflow answers 503 (the sender may retry) rather than 400.
	fromTrigger bool
	// rejectDuplicate makes a taken idempotency key an error instead of
	// answering with the run that holds it.
	rejectDuplicate bool
	// key, when set, is the run's idempotency key in place of the one in its
	// parameters (a retry's place in its original's retries).
	key string
	// resume, when set, makes the run continue an earlier run (a retry from
	// the failed step). It is called with the workflow as it is now and
	// refuses when that run's results cannot be carried over.
	resume func(wf *wftypes.Workflow) (*wfexec.Resume, error)
}

// reservedRun is a run whose execution row exists and that this process owns.
type reservedRun struct {
	wf   *wftypes.Workflow
	exec *wftypes.WorkflowExecution
	env  nodes.Env
	// base carries the run's scope, principal and event origin but none of
	// the caller's cancellation: the run and the write of its outcome outlive
	// the request that started it.
	base context.Context
	// queued marks a run of the ERP event trigger queue. The queue worker's
	// claim already moved its row to executing, and the row keeps its
	// idempotency key however the run ends: replaying a queued event is a
	// manual retry, never a redelivery.
	queued bool
	// resume carries the results of the run this one continues (nil for a run
	// from the start).
	resume *wfexec.Resume
}

// startAsync reserves a run and executes it in the background, returning the
// submitted record immediately. Callers follow it with GET /executions/{id}.
func (s *Service) startAsync(ctx context.Context, req runRequest) (*wftypes.WorkflowExecution, error) {
	run, existing, err := s.reserveRun(ctx, req)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	// Non-blocking so the caller gets an immediate 429 instead of queueing
	// without bound.
	select {
	case s.cfg.AsyncSem <- struct{}{}:
	default:
		s.failRun(run, "workflow execution queue is full")
		return nil, apperr.RateLimited("workflow execution queue is full; try again shortly")
	}
	safe.GoWG(run.base, s.cfg.AsyncWg, "erp.workflow.run.start_async", func(context.Context) {
		defer func() { <-s.cfg.AsyncSem }()
		if _, err := s.execute(run); err != nil {
			logRunFailure(run, err, "workflow.run.startAsync")
		}
	})
	return run.exec, nil
}

// startAndWait reserves a run, executes it and returns the finished record.
// Only the wait is the caller's: once reserved, the run does not depend on
// ctx. When the caller goes away (a webhook sender timing out, the scheduler
// stopping) startAndWait returns ctx's error at once and the run still
// completes and is recorded, tracked like a background run so shutdown drains
// or interrupts it.
func (s *Service) startAndWait(ctx context.Context, req runRequest) (*wftypes.WorkflowExecution, error) {
	run, existing, err := s.reserveRun(ctx, req)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	return s.executeAndWait(ctx, run)
}

// executeAndWait executes a run this process owns on its own goroutine,
// tracked like a background run, and waits for it for as long as ctx lives.
func (s *Service) executeAndWait(ctx context.Context, run *reservedRun) (*wftypes.WorkflowExecution, error) {
	type outcome struct {
		exec *wftypes.WorkflowExecution
		err  error
	}
	finished := make(chan outcome, 1)
	safe.GoWG(run.base, s.cfg.AsyncWg, "erp.workflow.run.execute_and_wait", func(context.Context) {
		sent := false
		defer func() {
			if !sent {
				finished <- outcome{nil, errors.New("workflow run panicked")}
			}
		}()
		exec, err := s.execute(run)
		sent = true
		finished <- outcome{exec, err}
		if err != nil && ctx.Err() != nil {
			// The caller stopped waiting: nobody else reports this failure.
			logRunFailure(run, err, "workflow.run.executeAndWait")
		}
	})
	select {
	case out := <-finished:
		return out.exec, out.err
	case <-ctx.Done():
		return nil, fmt.Errorf("stopped waiting for execution %s: %w", run.exec.ID, context.Cause(ctx))
	}
}

func logRunFailure(run *reservedRun, err error, location string) {
	logging.InfraEvent(run.base, slog.LevelError, "workflow.execution.run_failed",
		logging.ErrorAttr(err),
		slog.String("execution_id", run.exec.ID),
		slog.String("workflow_id", run.exec.WorkflowID),
		slog.String(logging.FieldFailureLocation, location),
	)
}

// reserveRun validates the start, decides who the run acts as and inserts its
// execution row (status submitted) with everything a replay needs: mode,
// definition snapshot, parameters and the sealed trigger payload. With an
// idempotency key the row id is derived from the key; when the key is already
// held the holder is returned as existing instead of a new run.
func (s *Service) reserveRun(ctx context.Context, req runRequest) (run *reservedRun, existing *wftypes.WorkflowExecution, err error) {
	if err := validateWorkflowID(req.workflowID); err != nil {
		return nil, nil, err
	}
	if s.runs.stopping.Load() {
		return nil, nil, apperr.ServiceUnavailable("server is shutting down; try again shortly")
	}
	wf, err := s.repo().GetWorkflow(ctx, req.workflowID)
	if err != nil {
		return nil, nil, err
	}
	if err := runnable(wf); err != nil {
		return nil, nil, err
	}
	env, err := req.env(ctx)
	if err != nil {
		return nil, nil, err
	}
	trigger := triggerOf(env)
	mode := req.mode
	if mode == "" {
		mode = modeFor(env, trigger.kind)
	}
	// Only a test run may execute a disabled workflow: that is how a draft is
	// tried out before it goes live.
	if mode != wftypes.ExecutionModeTest && !wf.Enabled {
		if req.fromTrigger {
			return nil, nil, apperr.ServiceUnavailable("workflow is disabled")
		}
		return nil, nil, apperr.BadRequest("workflow is disabled")
	}
	wf, err = s.resolveExecutionWorkflow(ctx, wf, mode)
	if err != nil {
		return nil, nil, err
	}
	var resume *wfexec.Resume
	if req.resume != nil {
		if resume, err = req.resume(wf); err != nil {
			return nil, nil, err
		}
	}
	startedBy := ""
	if caller := tenant.FromContext(ctx); caller.Role != "" {
		startedBy = caller.UserID
	}
	ctx, actingAs, err := actAs(ctx, wf)
	if err != nil {
		return nil, nil, err
	}
	scope := tenant.FromContext(ctx)

	now := time.Now()
	graph := wf.Graph()
	input := s.captureRunInput(ctx, env, trigger, startedBy, actingAs)
	exec := &wftypes.WorkflowExecution{
		ID:               uuid.NewString(),
		WorkflowID:       wf.ID,
		WorkflowName:     wf.Name,
		Status:           wftypes.StatusSubmitted,
		NodeExecutions:   []wftypes.NodeExecution{},
		Definition:       &graph,
		WorkflowVersion:  workflowVersion(wf),
		RuntimeVersion:   wfexec.RuntimeVersion,
		Mode:             mode,
		RetryOf:          req.retryOf,
		DeduplicationKey: cmp.Or(req.key, idempotencyKey(env.Parameters)),
		Input:            input,
		TenantID:         scope.TenantID,
		CompanyID:        scope.CompanyID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	exec.EntityType, exec.EntityID = runEntity(env, graph.Nodes)
	exposeRunInput(exec)
	if exec.DeduplicationKey != "" {
		exec.ID = idempotentExecutionID(scope.TenantID, scope.CompanyID, exec.DeduplicationKey)
	}

	holder, err := s.claimExecution(ctx, exec)
	if err != nil {
		return nil, nil, err
	}
	if holder != nil {
		if req.rejectDuplicate {
			return nil, nil, apperr.Conflict("an execution with this idempotency key already exists").
				WithDetails(map[string]any{"executionId": holder.ID, "status": holder.Status})
		}
		exposeRunInput(holder)
		return nil, holder, nil
	}
	run = &reservedRun{wf: wf, exec: exec, env: env, base: detachedRunContext(ctx, mode), resume: resume}
	if err := s.checkTenantRunCap(ctx, run); err != nil {
		return nil, nil, err
	}
	return run, nil, nil
}

// checkTenantRunCap refuses a reserved run when its workspace already has
// maxTenantConcurrentRuns runs executing. The row is kept as a skipped run that
// says why (nothing is dropped in silence), its idempotency key is released so
// the caller's retry starts a run, and the caller gets 429.
func (s *Service) checkTenantRunCap(ctx context.Context, run *reservedRun) error {
	executing, err := s.repo().CountExecutingRuns(ctx, run.exec.TenantID)
	if err != nil {
		return err
	}
	if executing < maxTenantConcurrentRuns {
		return nil
	}
	reason := fmt.Sprintf("Skipped: %d workflow runs were already in progress in this workspace, the most that may run at once. Try again in a moment.", executing)
	if _, err := s.recordOutcome(run, time.Now(), &wftypes.WorkflowExecution{Status: wftypes.StatusSkipped, Error: reason}, true); err != nil {
		logging.InfraEvent(run.base, slog.LevelError, "workflow.execution.record_skipped_failed",
			logging.ErrorAttr(err), slog.String("execution_id", run.exec.ID))
	}
	return apperr.RateLimited(fmt.Sprintf("too many workflow runs are in progress in this workspace (%d); try again shortly", executing))
}

// claimExecution inserts exec. When its idempotency key is already reserved it
// either takes over a reservation whose run did not reach an outcome (its key
// was released: never started, interrupted by shutdown or failed by the
// reaper; or it has been silent for longer than staleRunAfter) or returns the
// run that holds the key.
func (s *Service) claimExecution(ctx context.Context, exec *wftypes.WorkflowExecution) (holder *wftypes.WorkflowExecution, err error) {
	err = s.repo().CreateExecution(ctx, exec)
	if err == nil {
		return nil, nil
	}
	if exec.DeduplicationKey == "" || !errors.Is(err, wftypes.ErrExecutionExists) {
		return nil, err
	}
	reclaimed, err := s.repo().ReclaimExecution(ctx, exec, staleRunAfter)
	if err != nil {
		return nil, err
	}
	if reclaimed {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.reservation_reclaimed",
			slog.String("execution_id", exec.ID),
			slog.String("workflow_id", exec.WorkflowID),
		)
		return nil, nil
	}
	holder, err = s.repo().GetReservedExecution(ctx, exec.ID)
	if err != nil {
		return nil, err
	}
	if holder.WorkflowID != exec.WorkflowID || holder.DeduplicationKey != exec.DeduplicationKey {
		return nil, apperr.Conflict("idempotency key conflicts with another execution")
	}
	return holder, nil
}

// detachedRunContext builds the context a run executes under: the caller's
// scope, acting user, event origin and log correlation, without the caller's
// cancellation or ambient transaction.
func detachedRunContext(ctx context.Context, mode string) context.Context {
	base := tenant.DetachedScopeContext(ctx, "workflow", "run_"+mode, tenant.FromContext(ctx))
	base = nodes.WithActingUser(base, nodes.ActingUser(ctx))
	base = nodes.WithWorkflowName(base, nodes.WorkflowName(ctx))
	if origin, ok := events.WorkflowOriginFromContext(ctx); ok {
		base = events.WithWorkflowOrigin(base, origin)
	}
	return base
}

// modeFor derives how a run started from what it was started with.
func modeFor(env nodes.Env, triggerKind string) string {
	if env.TestRun {
		return wftypes.ExecutionModeTest
	}
	switch triggerKind {
	case wftypes.TriggerKindERPEvent:
		return wftypes.ExecutionModeEvent
	case wftypes.TriggerKindSchedule:
		return wftypes.ExecutionModeSchedule
	case wftypes.TriggerKindHTTP:
		return wftypes.ExecutionModeWebhook
	default:
		return wftypes.ExecutionModeManual
	}
}

func idempotencyKey(params map[string]any) string {
	key, _ := params[idempotencyParam].(string)
	return strings.TrimSpace(key)
}

// idempotentExecutionID must include companyID: two
// company-owned workflows in the same tenant can receive the same
// caller-supplied _idempotency_key. Without company in the hash, both
// companies compute the identical execution id, so company B's reservation
// insert collides on the primary key (not just the dedup unique index)
// before it ever gets a chance to be its own row.
func idempotentExecutionID(tenantID, companyID, deduplicationKey string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"\x00"+companyID+"\x00"+deduplicationKey)).String()
}
