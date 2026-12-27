package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// execute runs a reserved execution to its end and records the outcome. The
// returned error is a structural run error (e.g. a cyclic graph) or a failure
// to record the outcome; node failures are part of the returned record. It is
// the one place a run executes, whichever path reserved it.
func (s *Service) execute(run *reservedRun) (final *wftypes.WorkflowExecution, err error) {
	run.base = nodes.WithRun(withRunOrigin(run.base, run.exec.WorkflowID), nodes.Run{ID: run.exec.ID, WorkflowID: run.exec.WorkflowID})
	execID := run.exec.ID
	started := time.Now()
	runCtx, cancel := context.WithTimeout(run.base, runTimeout())
	defer cancel()
	s.cfg.Cancels.Store(execID, cancel)
	defer s.cfg.Cancels.Delete(execID)
	var progress *runProgress
	defer func() {
		if r := recover(); r != nil {
			logging.LogPanic(run.base, "workflow.run", r)
			panicErr := fmt.Errorf("run panicked: %v", r)
			final, err = s.finishRun(run, progress, started, runFailure(panicErr.Error()), false)
			err = errors.Join(panicErr, err)
		}
	}()

	// A queue row was moved to executing by the worker's claim, so its start
	// is only the first heartbeat; every other run is claimed here.
	var running bool
	if run.queued {
		running, err = s.repo().TouchExecution(run.base, execID)
	} else {
		running, err = s.repo().MarkExecutionRunning(run.base, execID, started)
	}
	if err != nil {
		return nil, fmt.Errorf("start execution %s: %w", execID, err)
	}
	if !running {
		// Cancelled (or failed by the reaper or the queue's recovery) between
		// its reservation and its start: nothing ran, the row already says why.
		return s.repo().GetReservedExecution(run.base, execID)
	}

	stopHeartbeat := s.startHeartbeat(run.base, execID, cancel)
	progress = s.watchRun(run)
	// Hooks, audit logs and templates see the id and mode the run is stored
	// under; the run is watched and stored step by step while it executes.
	runCtx = wfexec.WithRunOptions(runCtx, wfexec.RunOptions{
		ExecutionID: execID, Mode: run.exec.Mode, Observer: progress, Resume: run.resume,
	})
	result, execErr := s.exec().ExecuteWithEnv(runCtx, run.wf, run.env)
	stopHeartbeat()
	if result == nil {
		result = runFailure("executor produced no execution record")
		if execErr != nil {
			result.Error = fmt.Sprintf("executor produced no execution record: %v", execErr)
		}
	}
	// A run is interrupted only when shutdown stopped it. One that finished,
	// or failed on its own, while shutdown was cancelling it keeps the outcome
	// it reached: recording it as interrupted would invite a retry that
	// repeats every side effect, or hide the real error.
	interrupted := result.Status == wftypes.StatusCancelled &&
		s.runs.stopping.Load() && errors.Is(runCtx.Err(), context.Canceled)
	if interrupted {
		// Not "cancelled": nobody asked for this run to stop.
		result.Status = wftypes.StatusError
		result.Error = wftypes.ErrorRunInterrupted
	}
	final, err = s.finishRun(run, progress, started, result, interrupted && !run.queued)
	return final, errors.Join(execErr, err)
}

// finishRun ends a run that was started: it stops the step-by-step writes,
// stores the outcome, tells the run's watchers and raises the run's domain
// event. The order matters: nothing may overwrite the final record, and a
// watcher or subscriber that reads the run on hearing of its end must find
// that record. So both are told what the record holds, which is not always
// what the executor reported: a run that was cancelled or failed from outside
// while it went on executing keeps that outcome. A run whose outcome could not
// be stored is not announced at all; the stale-run reaper will settle it.
// progress is nil for a run that failed before it was watched.
func (s *Service) finishRun(run *reservedRun, progress *runProgress, started time.Time, result *wftypes.WorkflowExecution, releaseKey bool) (*wftypes.WorkflowExecution, error) {
	if progress != nil {
		progress.stop()
		if result.NodeExecutions == nil {
			// The executor did not report back (it panicked): keep what the
			// run was seen to do.
			result.NodeExecutions = progress.settle()
		}
	}
	final, err := s.recordOutcome(run, started, result, releaseKey)
	if err != nil {
		return final, err
	}
	var unannounced []wftypes.NodeExecution
	if progress != nil {
		unannounced = progress.takeChanged()
	}
	s.announceRunEnd(final, unannounced)
	// A run that gave up its idempotency key (interrupted by shutdown, or
	// failed by the reaper meanwhile) raises no event: its trigger will be
	// delivered again, and the same execution then reports how it really went.
	if keyReleased := run.exec.DeduplicationKey != "" && final.DeduplicationKey == ""; !keyReleased {
		s.runEnded(run, final)
	}
	return final, nil
}

// recordOutcome completes result with the run's identity (the executor knows
// nothing of how the run started) and writes it. releaseKey gives up the run's
// idempotency key with the same write: the run did not reach an outcome of its
// own (it never started, or shutdown stopped it), so a redelivery of its
// trigger must run instead of being answered with this record. The returned
// record carries the outcome as it is stored (see Repository.UpdateExecution).
func (s *Service) recordOutcome(run *reservedRun, started time.Time, result *wftypes.WorkflowExecution, releaseKey bool) (*wftypes.WorkflowExecution, error) {
	now := time.Now()
	final := *run.exec
	final.Status = result.Status
	final.Error = result.Error
	// A resumed run adds to what it used before it parked.
	final.Usage = run.exec.Usage + result.Usage
	final.NodeExecutions = result.NodeExecutions
	// Not stored: only the caller that waited for the run reads them.
	final.Results = result.Results
	final.StartedAt = result.StartedAt
	final.EndedAt = result.EndedAt
	if result.Definition != nil {
		final.Definition = result.Definition
	}
	if result.RuntimeVersion != "" {
		final.RuntimeVersion = result.RuntimeVersion
	}
	if final.StartedAt == nil {
		final.StartedAt = &started
	}
	if final.EndedAt == nil {
		final.EndedAt = &now
	}
	if final.NodeExecutions == nil {
		final.NodeExecutions = []wftypes.NodeExecution{}
	}
	final.UpdatedAt = now
	write := s.repo().UpdateExecution
	if releaseKey {
		final.DeduplicationKey = ""
		write = s.repo().ReleaseExecution
	} else if final.Status == wftypes.StatusWaiting {
		// The run parked at a waiting step: it is stored with what it waits for.
		write = s.parkRun
	}

	ctx, cancel := context.WithTimeout(run.base, runPersistTimeout)
	defer cancel()
	if err := write(ctx, &final); err != nil {
		logUpdateExecutionError(ctx, final.ID, "record_outcome", err)
		return &final, fmt.Errorf("record execution %s: %w", final.ID, err)
	}
	return &final, nil
}

// failRun records a reserved run that never started as failed and releases
// its idempotency key: the caller is told to try again, and the same key must
// then start a run.
func (s *Service) failRun(run *reservedRun, message string) {
	if _, err := s.recordOutcome(run, time.Now(), runFailure(message), true); err != nil {
		logging.InfraEvent(run.base, slog.LevelError, "workflow.execution.fail_run_failed",
			logging.ErrorAttr(err),
			slog.String("execution_id", run.exec.ID),
			slog.String(logging.FieldFailureLocation, "workflow.run.failRun"),
		)
	}
}

// runFailure is the outcome of a run that failed outside its nodes.
func runFailure(message string) *wftypes.WorkflowExecution {
	return &wftypes.WorkflowExecution{Status: wftypes.StatusError, Error: message}
}

// startHeartbeat keeps a running execution's updated_at fresh until stop is
// called. When the row is no longer running (cancelled through another
// replica, or failed by the stale-run reaper) it cancels the run.
func (s *Service) startHeartbeat(ctx context.Context, execID string, cancelRun context.CancelFunc) (stop func()) {
	done := make(chan struct{})
	finished := make(chan struct{})
	safe.Go(ctx, "erp.workflow.run.heartbeat", func(ctx context.Context) {
		defer close(finished)
		ticker := time.NewTicker(s.heartbeatInterval())
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				beatCtx, cancel := context.WithTimeout(ctx, runPersistTimeout)
				running, err := s.repo().TouchExecution(beatCtx, execID)
				cancel()
				if err != nil {
					logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.heartbeat_failed",
						logging.ErrorAttr(err),
						slog.String("execution_id", execID),
					)
					continue
				}
				if !running {
					cancelRun()
					return
				}
			}
		}
	})
	return func() {
		close(done)
		<-finished
	}
}

// InterruptRuns stops every run this process owns because the process is
// shutting down: new runs are refused and each in-flight run is cancelled and
// recorded as interrupted with its idempotency key released, so it can be
// retried, or run again when its trigger is redelivered, instead of looking as
// if it were still executing. It returns how many runs were told to stop.
func (s *Service) InterruptRuns() int {
	s.runs.stopping.Store(true)
	interrupted := 0
	s.cfg.Cancels.Range(func(_, value any) bool {
		if cancel, ok := value.(context.CancelFunc); ok {
			cancel()
			interrupted++
		}
		return true
	})
	return interrupted
}

func logUpdateExecutionError(ctx context.Context, execID, step string, err error) {
	logging.InfraEvent(ctx, slog.LevelError, "workflow.execution.update_failed",
		logging.ErrorAttr(err),
		slog.String("execution_id", execID),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldFailureLocation, "workflow.run"),
	)
}
