package orchestration

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	DefaultProcessWorkers   = 2
	DefaultProcessQueueSize = 256
	processRecoverLimit     = 100
	processRecoveryInterval = time.Minute
	processSubmitRetryDelay = 20 * time.Millisecond
)

// ProcessRunWorker runs async logic process advances on a bounded queue.
type ProcessRunWorker struct {
	host             ProcessRunHost
	jobs             chan ProcessRunJob
	done             chan struct{}
	wg               sync.WaitGroup
	workers          int
	recoveryInterval time.Duration
	// mu guards closed and scheduled, and serializes sends on jobs with Shutdown.
	mu     sync.Mutex
	closed bool
	// scheduled holds the runs that have a job queued or executing. A run is
	// accepted once: recovery passes and repeated submits for it are no-ops
	// until that job finishes.
	scheduled map[string]struct{}
	submitted atomic.Int64
	processed atomic.Int64
	failed    atomic.Int64
	dropped   atomic.Int64
}

// ProcessRunWorkerStats is a point-in-time worker snapshot.
type ProcessRunWorkerStats struct {
	Submitted     int64 `json:"submitted"`
	Processed     int64 `json:"processed"`
	Failed        int64 `json:"failed"`
	Dropped       int64 `json:"dropped"`
	QueueDepth    int   `json:"queue_depth"`
	QueueCapacity int   `json:"queue_capacity"`
}

// NewProcessRunWorker builds a worker over a ProcessRunHost.
func NewProcessRunWorker(host ProcessRunHost, workers, queueSize int) *ProcessRunWorker {
	if workers <= 0 {
		workers = DefaultProcessWorkers
	}
	if queueSize <= 0 {
		queueSize = DefaultProcessQueueSize
	}
	return &ProcessRunWorker{
		host:             host,
		jobs:             make(chan ProcessRunJob, queueSize),
		done:             make(chan struct{}),
		scheduled:        make(map[string]struct{}),
		workers:          workers,
		recoveryInterval: processRecoveryInterval,
	}
}

// Start launches worker goroutines and pending-run recovery.
func (w *ProcessRunWorker) Start(ctx context.Context) {
	for i := 0; i < w.workers; i++ {
		w.wg.Add(1)
		safe.GoFunc("erp.workflow.process_run.worker", w.worker)
	}
	w.wg.Add(1)
	safe.Go(ctx, "erp.workflow.process_run.recover_pending", w.recoverPending)
}

func (w *ProcessRunWorker) recoverPending(ctx context.Context) {
	defer w.wg.Done()
	ticker := time.NewTicker(w.recoveryInterval)
	defer ticker.Stop()
	for {
		w.recoverPass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-w.done:
			return
		case <-ticker.C:
		}
	}
}

func (w *ProcessRunWorker) recoverPass(ctx context.Context) {
	// Start runs on logging.RootContext, which carries no tenant.Scope.
	// logic_process_runs is FORCE ROW LEVEL SECURITY and recovery must see
	// every tenant's in-flight runs, so it reads with a bypass scope.
	bypassCtx := tenant.BypassContext(ctx)
	total, reenqueued := 0, 0
	afterID := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.done:
			return
		default:
		}
		runs, err := w.host.ListActiveProcessRuns(bypassCtx, processRecoverLimit, afterID)
		if err != nil {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"workflow.logic_process_worker.recovery_query_failed",
				logging.ErrorAttr(err),
				slog.String("failure_location", "workflow.orchestration.ProcessRunWorker.recoverPending"),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
			)
			return
		}
		if len(runs) > 0 && runs[len(runs)-1].ID <= afterID {
			logging.InfraEvent(ctx, slog.LevelError, "workflow.logic_process_worker.invalid_recovery_cursor",
				slog.String("after_id", afterID), slog.String("last_id", runs[len(runs)-1].ID))
			return
		}
		total += len(runs)
		for _, run := range runs {
			if w.isScheduled(run.ID) {
				continue
			}
			if run.Status == "running" && !run.UpdatedAt.IsZero() && time.Since(run.UpdatedAt) <= wftypes.ProcessRunStaleLease {
				continue
			}
			for {
				if w.submitRecoveredRunWithRetry(ctx, run) {
					reenqueued++
					break
				}
				if !safe.SleepOrDone(ctx, w.done, recoverSubmitBackoff) {
					return
				}
			}
		}
		if len(runs) > 0 {
			afterID = runs[len(runs)-1].ID
		}
		if len(runs) < processRecoverLimit {
			break
		}
	}
	if total > 0 {
		logging.InfraEvent(
			ctx,
			slog.LevelInfo,
			"workflow.logic_process_worker.pending_runs_reenqueued",
			slog.Int("count", total),
			slog.Int("reenqueued", reenqueued),
			slog.String("failure_location", "workflow.orchestration.ProcessRunWorker.recoverPending"),
		)
	}
}

// recoverSubmitRetries/recoverSubmitBackoff bound each submission round;
// recoverPending repeats a failed round until it succeeds or shuts down.
const recoverSubmitRetries = 3

var recoverSubmitBackoff = 250 * time.Millisecond

// submitRecoveredRunWithRetry tries one bounded round of queue submissions.
func (w *ProcessRunWorker) submitRecoveredRunWithRetry(ctx context.Context, run PendingProcessRun) bool {
	// A resumed run has no signed-in user: it acts as the user who started it.
	scope := tenant.Scope{TenantID: run.TenantID, CompanyID: run.CompanyID, UserID: run.StartedBy}
	job := ProcessRunJob{
		RunID: run.ID,
		Scope: scope,
		Ctx:   nodes.WithActingUser(tenant.DetachedScopeContext(ctx, "workflow", "logic_process_recovery", scope), run.StartedBy),
	}
	for attempt := 0; attempt < recoverSubmitRetries; attempt++ {
		if attempt > 0 {
			if !safe.SleepOrDone(ctx, w.done, recoverSubmitBackoff) {
				return false
			}
		}
		if w.Submit(ctx, job) {
			return true
		}
	}
	logging.InfraEvent(
		ctx,
		slog.LevelError,
		"workflow.logic_process_worker.recovery_submit_failed",
		slog.String("run_id", run.ID),
		slog.String("tenant_id", run.TenantID),
		slog.Int("attempts", recoverSubmitRetries),
		slog.String("failure_location", "workflow.orchestration.ProcessRunWorker.submitRecoveredRunWithRetry"),
		slog.String("error_kind", string(logging.ErrorKindInfra)),
	)
	return false
}

// Submit enqueues a job. It returns true once the run has a job queued or
// executing (a run that already has one is not queued again) and false if the
// worker is shut down or the queue stays full.
func (w *ProcessRunWorker) Submit(ctx context.Context, job ProcessRunJob) bool {
	// Detach at enqueue so processJob keeps the request/trace correlation of
	// the submitting HTTP or recovery path.
	if job.Ctx == nil {
		job.Ctx = tenant.DetachedScopeContext(ctx, "workflow", "logic_process_worker", job.Scope)
	}

	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	retry := time.NewTicker(processSubmitRetryDelay)
	defer retry.Stop()
	for {
		if ctx.Err() != nil {
			return false
		}
		w.mu.Lock()
		if w.closed {
			w.mu.Unlock()
			return false
		}
		if _, queued := w.scheduled[job.RunID]; queued {
			w.mu.Unlock()
			return true
		}
		select {
		case w.jobs <- job:
			w.scheduled[job.RunID] = struct{}{}
			w.submitted.Add(1)
			w.mu.Unlock()
			return true
		default:
			w.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return false
		case <-w.done:
			return false
		case <-retry.C:
		case <-timer.C:
			w.dropped.Add(1)
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"workflow.logic_process_worker.queue_full",
				slog.String("run_id", job.RunID),
				slog.Int64("dropped_total", w.dropped.Load()),
				slog.String("failure_location", "workflow.orchestration.ProcessRunWorker.Submit"),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
			)
			return false
		}
	}
}

// Stats returns a point-in-time snapshot.
func (w *ProcessRunWorker) Stats() ProcessRunWorkerStats {
	return ProcessRunWorkerStats{
		Submitted:     w.submitted.Load(),
		Processed:     w.processed.Load(),
		Failed:        w.failed.Load(),
		Dropped:       w.dropped.Load(),
		QueueDepth:    len(w.jobs),
		QueueCapacity: cap(w.jobs),
	}
}

// Shutdown stops workers and waits for in-flight jobs (or ctx cancel).
func (w *ProcessRunWorker) Shutdown(ctx context.Context) error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.done)
		close(w.jobs)
	}
	w.mu.Unlock()
	done := make(chan struct{})
	safe.GoFunc("erp.workflow.process_run.shutdown", func() {
		defer close(done)
		w.wg.Wait()
	})

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *ProcessRunWorker) worker() {
	defer w.wg.Done()
	for job := range w.jobs {
		w.processJob(job)
	}
}

func (w *ProcessRunWorker) isScheduled(runID string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, scheduled := w.scheduled[runID]
	return scheduled
}

func (w *ProcessRunWorker) unschedule(runID string) {
	w.mu.Lock()
	delete(w.scheduled, runID)
	w.mu.Unlock()
}

func (w *ProcessRunWorker) processJob(job ProcessRunJob) {
	defer w.unschedule(job.RunID)
	ctx := job.Ctx
	defer func() {
		if r := recover(); r != nil {
			w.failed.Add(1)
			logging.LogPanic(ctx, "workflow.logic_process_worker", r)
		}
	}()
	if err := w.host.AdvanceLogicProcessRun(ctx, job.RunID); err != nil {
		w.failed.Add(1)
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"workflow.logic_process_worker.async_run_failed",
			slog.String("run_id", job.RunID),
			logging.ErrorAttr(err),
			slog.String("failure_location", "workflow.orchestration.ProcessRunWorker.processJob"),
			slog.String("error_kind", string(logging.ErrorKindInfra)),
		)
		return
	}
	w.processed.Add(1)
}
