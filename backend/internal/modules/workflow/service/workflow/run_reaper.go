package workflowsvc

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// staleRunSweepInterval is how often the reaper looks for dead runs.
	staleRunSweepInterval = time.Minute
	// staleRunSweepBatch bounds one reaper statement; a sweep repeats it until
	// a batch comes back short.
	staleRunSweepBatch = 200
)

// ReapStaleRuns fails runs whose process died before recording an outcome
// (deploy rollover, crash): once now, so runs orphaned by the previous process
// are settled at startup, then every staleRunSweepInterval until ctx is done.
// Without it such a run stays "executing" forever and its idempotency key
// swallows every redelivery of the trigger.
func (s *Service) ReapStaleRuns(ctx context.Context) {
	ticker := time.NewTicker(staleRunSweepInterval)
	defer ticker.Stop()
	for {
		s.sweepStaleRuns(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sweepStaleRuns fails every run that has not sent a heartbeat for
// staleRunAfter, or that still claims to be running runOverrunGrace past the
// run timeout. Both ages are judged by the database, on the clock that stamps
// the heartbeats, never against this replica's own clock. Failed runs keep
// their replay input, so they can be retried, and release their idempotency
// key. It returns how many runs it failed.
func (s *Service) sweepStaleRuns(ctx context.Context) int {
	// The sweep spans tenants, like the scheduler's trigger load.
	sysCtx := tenant.BypassContext(ctx)
	total := 0
	for ctx.Err() == nil {
		failed, err := s.repo().FailStaleExecutions(sysCtx, staleRunAfter, runTimeout()+runOverrunGrace, staleRunSweepBatch)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "workflow.execution.stale_sweep_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "workflow.run.sweepStaleRuns"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
			break
		}
		total += failed
		if failed < staleRunSweepBatch {
			break
		}
	}
	if total > 0 {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.execution.stale_runs_failed",
			slog.Int("count", total),
			slog.Duration("silent_for", staleRunAfter),
		)
	}
	return total
}
