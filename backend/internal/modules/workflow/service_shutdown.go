package workflow

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// maxRunDrainWait bounds how long shutdown lets in-flight runs finish on
	// their own when the caller sets no deadline.
	maxRunDrainWait = 10 * time.Minute
	// runInterruptReserve is the part of the shutdown budget kept back for
	// stopping runs that are still going and recording them as interrupted.
	runInterruptReserve = 5 * time.Second

	maxProcessWorkerShutdownWait = 10 * time.Second
)

var errRunDrainTimeout = errors.New("workflow: timed out waiting for in-flight runs to finish")

// Shutdown drains service-owned background work that sits outside the runtime
// loop itself, keeping module shutdown orchestration out of the composition
// root and alongside the service state it owns.
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = logging.RootContext("workflow", "shutdown")
	}

	s.StopFlagCache()
	s.hooks.close()
	if err := s.drainRuns(ctx); err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelWarn,
			"workflow.shutdown.run_drain_incomplete",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.service.Shutdown.drainRuns"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "workflow"),
			slog.String("operation", "shutdown"),
		)
	}
	workerCtx, cancel := boundedShutdownContext(ctx, maxProcessWorkerShutdownWait)
	defer cancel()
	if err := s.stopProcessRunWorker(workerCtx); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.process_worker.shutdown_error",
			logging.ErrorAttr(err))
	}
	if s.logic != nil {
		if err := s.logic.Close(workerCtx); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "workflow.logic.shutdown_error",
				logging.ErrorAttr(err))
		}
	}
	return nil
}

// drainRuns lets in-flight runs finish. Runs still going shortly before the
// shutdown budget ends are interrupted, which records them as failed with an
// "interrupted" error instead of leaving them looking as if they were still
// executing; the rest of the budget is theirs to write that record. It returns
// an error when runs are still not done at the end of the budget (a node that
// ignores cancellation); the stale-run reaper, or for a queued ERP event run
// the queue's own recovery, settles those after restart.
func (s *Service) drainRuns(ctx context.Context) error {
	done := make(chan struct{})
	safe.GoFunc("erp.workflow.drain_runs", func() {
		defer close(done)
		s.asyncWg.Wait()
	})

	drainBudget := maxRunDrainWait
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)
		drainBudget = remaining - min(runInterruptReserve, remaining/2)
	}
	drain := time.NewTimer(max(drainBudget, 0))
	defer drain.Stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
	case <-drain.C:
	}

	interrupted := s.workflowSvc().InterruptRuns()
	logging.InfraEvent(ctx, slog.LevelWarn, "workflow.shutdown.runs_interrupted",
		slog.Int("count", interrupted),
		slog.String("module", "workflow"),
		slog.String("operation", "shutdown"),
	)
	record := time.NewTimer(runInterruptReserve)
	defer record.Stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
	case <-record.C:
	}
	return errRunDrainTimeout
}

func boundedShutdownContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = logging.RootContext("workflow", "shutdown_timeout")
	}
	if deadline, ok := parent.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}
	return context.WithTimeout(parent, timeout)
}
