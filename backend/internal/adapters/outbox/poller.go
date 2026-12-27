package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	defaultPollerMaxBackoffMultiple = 5
	// writtenPollDelay is how soon after an event is enqueued the poller looks
	// for it. The enqueuing transaction commits in between; one that takes
	// longer is found by the next poll, an Interval later.
	writtenPollDelay = 300 * time.Millisecond
)

// signalWritten wakes the poller without waiting for it: an idle poller backs
// off to several Intervals, too long for an approval a cashier stands waiting
// for. A signal nobody has read yet covers this event too.
func (o *PostgresOutbox) signalWritten() {
	select {
	case o.written <- struct{}{}:
	default:
	}
}

// PollerConfig makes the outbox poller policy explicit without changing its
// delivery semantics.
type PollerConfig struct {
	Interval           time.Duration
	BatchSize          int
	MaxBackoffMultiple int
	PurgeEvery         int
	MetricsEvery       int
	BacklogThreshold   int64
	DeliveredRetention time.Duration
}

// DefaultPollerConfig returns the canonical runtime policy used by RunPoller.
func DefaultPollerConfig(interval time.Duration, batchSize int) PollerConfig {
	return PollerConfig{
		Interval:           interval,
		BatchSize:          batchSize,
		MaxBackoffMultiple: defaultPollerMaxBackoffMultiple,
		PurgeEvery:         purgeEvery,
		MetricsEvery:       metricsEvery,
		BacklogThreshold:   backlogBackpressureThreshold,
		DeliveredRetention: defaultRetention,
	}
}

func (cfg PollerConfig) normalized(defaultRetentionWindow time.Duration) PollerConfig {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Second
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.MaxBackoffMultiple <= 0 {
		cfg.MaxBackoffMultiple = defaultPollerMaxBackoffMultiple
	}
	if cfg.PurgeEvery <= 0 {
		cfg.PurgeEvery = purgeEvery
	}
	if cfg.MetricsEvery <= 0 {
		cfg.MetricsEvery = metricsEvery
	}
	if cfg.BacklogThreshold <= 0 {
		cfg.BacklogThreshold = backlogBackpressureThreshold
	}
	if cfg.DeliveredRetention <= 0 {
		cfg.DeliveredRetention = defaultRetentionWindow
	}
	return cfg
}

// RunPollerWithConfig runs the outbox poller with an explicit operational policy.
//
// Repair 1: this loop runs on a raw job/root context with no tenant.Scope.
// event_outbox has FORCE ROW LEVEL SECURITY, so without a bypass scope every
// poll silently matches zero pending rows -- no error, no delivery, an
// "empty backlog" logged forever. Match the dead-letter path, which already
// bypasses for the same reason.
func (o *PostgresOutbox) RunPollerWithConfig(ctx context.Context, bus *events.Bus, cfg PollerConfig) {
	ctx = tenant.BypassContext(ctx)
	cfg = cfg.normalized(o.effectiveRetention())
	backoff := cfg.Interval
	idleInterval := cfg.Interval
	maxIdleInterval := cfg.Interval * time.Duration(cfg.MaxBackoffMultiple)
	pollsSincePurge := 0
	pollsSinceMetrics := 0

	timer := time.NewTimer(cfg.Interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-o.written:
			idleInterval = cfg.Interval
			if cfg.Interval <= writtenPollDelay {
				continue
			}
			if safe.SleepContext(ctx, writtenPollDelay) != nil {
				return
			}
			timer.Reset(0)
		case <-timer.C:
			n, err := o.drainAvailableBatches(ctx, bus, cfg.BatchSize)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "outbox.poll.failed",
					slog.Duration("backoff", backoff),
					logging.ErrorAttr(err),
					slog.Bool(logging.FieldRetryable, true),
				)
				backoff *= 2
				maxBackoff := cfg.Interval * time.Duration(cfg.MaxBackoffMultiple)
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				if waitAmt := backoff - cfg.Interval; waitAmt > 0 {
					if err := safe.SleepContext(ctx, waitAmt); err != nil {
						return
					}
				}
				timer.Reset(cfg.Interval)
				continue
			}
			backoff = cfg.Interval
			if n > 0 {
				idleInterval = cfg.Interval
			}

			pollsSinceMetrics++
			if pollsSinceMetrics >= cfg.MetricsEvery {
				pollsSinceMetrics = 0
				o.emitBacklogMetrics(ctx)
				// The backlog COUNT runs with the gauges, not on every poll: it
				// only warns, the poller drains as fast as it can either way.
				if throttled, backlog := o.shouldThrottlePollWithThreshold(ctx, cfg.BacklogThreshold); throttled {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "outbox.poll.backpressure",
						slog.Int64("backlog", backlog),
						slog.Int64("threshold", cfg.BacklogThreshold),
						slog.Duration("interval", cfg.Interval),
						slog.Bool("still_draining", true),
					)
				}
			}

			pollsSincePurge++
			if pollsSincePurge >= cfg.PurgeEvery {
				pollsSincePurge = 0
				o.purgeDeliveredRows(ctx, cfg.DeliveredRetention)
			}

			if n == 0 {
				if idleInterval < maxIdleInterval {
					idleInterval *= 2
					if idleInterval > maxIdleInterval {
						idleInterval = maxIdleInterval
					}
				}
				timer.Reset(idleInterval)
				continue
			}
			timer.Reset(cfg.Interval)
		}
	}
}

func (o *PostgresOutbox) drainAvailableBatches(ctx context.Context, bus *events.Bus, batchSize int) (int, error) {
	var delivered int
	for {
		n, claimed, err := o.pollAndDeliver(ctx, bus, batchSize)
		delivered += n
		if err != nil {
			return delivered, err
		}
		if n > 0 {
			logging.InfraEvent(
				ctx, slog.LevelDebug, "outbox.batch.delivered",
				slog.Int("batch_count", n),
			)
		}
		if claimed < batchSize {
			return delivered, nil
		}
		if ctx.Err() != nil {
			return delivered, ctx.Err()
		}
	}
}

func (o *PostgresOutbox) purgeDeliveredRows(ctx context.Context, retention time.Duration) {
	purged, err := o.PurgeDelivered(ctx, time.Now().Add(-retention))
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "outbox.purge.failed",
			logging.ErrorAttr(err),
			slog.Bool(logging.FieldRetryable, true),
		)
		return
	}
	if purged > 0 {
		logging.InfraEvent(
			ctx, slog.LevelDebug, "outbox.purge.completed",
			slog.Int64("purged_rows", purged),
			slog.Duration("retention", retention),
		)
	}
}
