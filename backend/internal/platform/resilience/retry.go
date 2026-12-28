package resilience

import (
	"context"
	"log/slog"
	"math/rand"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RetryConfig holds configuration for the retry strategy.
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	// ShouldRetry is an optional predicate called after each failed attempt.
	// If it returns false the retry loop breaks immediately and the error is
	// returned to the caller without waiting for further attempts. When nil,
	// all errors are retried (previous behaviour). Use this to short-circuit
	// permanent failures such as 4xx HTTP status codes or validation errors
	// that will never succeed with the same inputs.
	ShouldRetry func(error) bool
}

// Retry executes fn with exponential backoff up to MaxAttempts times.
// Returns the last error if all attempts fail.
func Retry(ctx context.Context, cfg RetryConfig, fn func(ctx context.Context) error) error {
	var lastErr error
	for attempt := 1; attempt <= cfg.MaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		lastErr = fn(ctx)
		if lastErr == nil {
			return nil
		}

		// If the caller supplied a predicate and it says this error is not
		// retryable (e.g. a permanent 4xx status), bail out immediately.
		if cfg.ShouldRetry != nil && !cfg.ShouldRetry(lastErr) {
			return lastErr
		}

		if attempt == cfg.MaxAttempts {
			break
		}

		fullDelay := cfg.BaseDelay * time.Duration(1<<(attempt-1))
		if fullDelay > cfg.MaxDelay {
			fullDelay = cfg.MaxDelay
		}
		// Add jitter: random value between 50% and 100% of the computed delay
		// to prevent thundering herd on concurrent retries.
		//nolint:gosec // G404: non-security retry jitter.
		delay := fullDelay/2 + time.Duration(rand.Int63n(int64(fullDelay/2)+1))

		lctx := logging.WithOperation(ctx, "resilience", "retry")
		logging.InfraEvent(
			lctx, slog.LevelDebug, "resilience.retry.backoff",
			slog.Int("attempt", attempt),
			slog.Int("max_attempts", cfg.MaxAttempts),
			slog.Duration("delay", delay),
			logging.ErrorAttr(lastErr),
		)

		if err := safe.SleepContext(ctx, delay); err != nil {
			return err
		}
	}
	return lastErr
}
