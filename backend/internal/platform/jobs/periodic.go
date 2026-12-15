package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RunPeriodic executes runOnce immediately, then every interval until ctx is cancelled.
// loopStartedEvent and loopStoppedEvent are structured log event names (e.g. "job.foo.loop_started").
func RunPeriodic(
	ctx context.Context,
	jobKey string,
	interval time.Duration,
	loopStartedEvent, loopStoppedEvent string,
	runOnce func(),
) {
	if jobKey == "" {
		jobKey = "unknown"
	}
	jobCtx := logging.WithLogger(ctx, logging.L(ctx).With("job_key", jobKey))
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logging.InfraEvent(
		jobCtx, slog.LevelInfo, loopStartedEvent,
		slog.Duration("interval", interval),
	)

	// Recover per tick so a single panicking run does NOT kill the loop. For
	// non-critical jobs the runner's outer recover fires only once and never
	// restarts the goroutine, so without this a single bad tick would silently
	// disable the entire periodic job (retention/archival/cleanup/...) until the
	// process restarts.
	safeRunOnce := func() {
		defer func() {
			if p := recover(); p != nil {
				logging.LogPanic(jobCtx, loopStartedEvent+".tick", p)
			}
		}()
		runOnce()
	}

	safeRunOnce()
	for {
		select {
		case <-ctx.Done():
			logging.InfraEvent(jobCtx, slog.LevelInfo, loopStoppedEvent)
			return
		case <-ticker.C:
			// select picks randomly when both cases are ready; never start a
			// run after shutdown was requested.
			if ctx.Err() != nil {
				continue
			}
			safeRunOnce()
		}
	}
}

// recoverTick runs one tick of a job's own loop and logs a panic instead of
// letting it end the loop: the runner does not restart a non-critical job, so
// one bad tick would otherwise stop retention, archival, backups or the
// monitors until the next deploy.
func recoverTick(ctx context.Context, event string, tick func()) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, event, p)
		}
	}()
	tick()
}
