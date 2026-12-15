package repository

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	slowQueryThreshold     = 100 * time.Millisecond
	slowQueryWarnThreshold = 250 * time.Millisecond
)

var (
	currentSlowQueryThreshold            = slowQueryThreshold
	currentSlowQueryWarnThreshold        = slowQueryWarnThreshold
	currentQueryLogSampleEvery    uint64 = 1
	queryLogCounter               uint64
)

var (
	queryLogPool            *pgxpool.Pool
	queryLogPoolStatsOnSlow atomic.Bool
)

// ConfigureQueryLogPool attaches an optional pool for slow/error log enrichment (STAT fields).
// Passing nil disables pool stats regardless of logStatsOnSlow.
func ConfigureQueryLogPool(p *pgxpool.Pool, logStatsOnSlow bool) {
	queryLogPool = p
	queryLogPoolStatsOnSlow.Store(logStatsOnSlow && p != nil)
}

func maybePoolStatsAttrs() []slog.Attr {
	if queryLogPool == nil || !queryLogPoolStatsOnSlow.Load() {
		return nil
	}
	st := queryLogPool.Stat()
	return []slog.Attr{
		slog.Int("db_pool_acquired_conns", int(st.AcquiredConns())),
		slog.Int("db_pool_idle_conns", int(st.IdleConns())),
		slog.Int("db_pool_total_conns", int(st.TotalConns())),
		slog.Int("db_pool_max_conns", int(st.MaxConns())),
	}
}

// ConfigureSlowQueryThresholds sets runtime thresholds for slow query logging.
// Values <= 0 fall back to defaults. warnThreshold is clamped to be >= slowThreshold.
func ConfigureSlowQueryThresholds(slowThreshold, warnThreshold time.Duration) {
	if slowThreshold <= 0 {
		slowThreshold = slowQueryThreshold
	}
	if warnThreshold <= 0 {
		warnThreshold = slowQueryWarnThreshold
	}
	if warnThreshold < slowThreshold {
		warnThreshold = slowThreshold
	}
	currentSlowQueryThreshold = slowThreshold
	currentSlowQueryWarnThreshold = warnThreshold
}

// ConfigureQueryLogSampling controls debug query metadata sampling in the normal path.
// Values <= 1 mean "log every query"; larger values log roughly 1/N queries.
func ConfigureQueryLogSampling(sampleEvery int) {
	if sampleEvery <= 1 {
		currentQueryLogSampleEvery = 1
		return
	}
	currentQueryLogSampleEvery = uint64(sampleEvery)
}

// TrackQuery records metrics, logs slow queries, and creates an OTel span.
// Call it via:
//
//	defer TrackQuery(ctx, "List", "Product", time.Now())()
//
// Optional queryName (e.g. sqlc symbol or repository helper) enriches slow-path logs.
// The returned function captures the elapsed time and logs/records it.
func TrackQuery(ctx context.Context, operation, entity string, start time.Time, queryName ...string) func() {
	qn := ""
	if len(queryName) > 0 {
		qn = queryName[0]
	}
	ctx = logging.WithRequestPhase(ctx, logging.PhaseRepo)
	_, span := observability.StartSpan(ctx, "db."+operation)
	span.SetAttributes(
		attribute.String("db.operation", operation),
		attribute.String("db.entity", entity),
	)
	if qn != "" {
		span.SetAttributes(attribute.String("db.query_name", qn))
	}
	return func() {
		elapsed := time.Since(start)
		queryLabel := operation + ":" + entity
		isSlow := elapsed >= currentSlowQueryThreshold

		metricEntity := metricEntityLabel(entity)
		observability.RecordDBQuery(operation+":"+metricEntity, elapsed, nil)
		observability.RecordEntityQueryDuration(metricEntity, operation, elapsed)

		span.SetAttributes(attribute.Int64("db.duration_ms", elapsed.Milliseconds()))
		span.End()

		if isSlow || shouldSampleQueryLog() {
			attrs := []slog.Attr{
				slog.String("operation", operation),
				slog.String("entity", entity),
				slog.String("query_fingerprint", queryLabel),
				slog.Int64("duration_ms", elapsed.Milliseconds()),
				slog.Int64("slow_threshold_ms", currentSlowQueryThreshold.Milliseconds()),
				slog.Bool("is_slow", isSlow),
			}
			if qn != "" {
				attrs = append(attrs, slog.String("query_name", qn))
			}
			logging.InfraEvent(ctx, slog.LevelDebug, "db.query.completed", attrs...)
		}

		if isSlow {
			attrs := []slog.Attr{
				slog.String("operation", operation),
				slog.String("entity", entity),
				slog.String("query_fingerprint", queryLabel),
				slog.Duration("duration", elapsed),
				slog.String("latency_bucket", logging.LatencyBucketMS(elapsed.Milliseconds())),
				slog.Int64("warn_threshold_ms", currentSlowQueryWarnThreshold.Milliseconds()),
			}
			if qn != "" {
				attrs = append(attrs, slog.String("query_name", qn))
			}
			attrs = append(attrs, maybePoolStatsAttrs()...)
			// Escalate to Error once a query crosses the (higher) warn threshold so
			// alerting can distinguish "slow" from "needs immediate attention".
			level := slog.LevelWarn
			if elapsed >= currentSlowQueryWarnThreshold {
				level = slog.LevelError
			}
			logging.InfraEvent(ctx, level, "db.query.slow", attrs...)
		}
	}
}

// metricEntityLabel is the entity's registered name: one label value per
// entity however the caller spelled it ("SalesOrder", "sales_order",
// "SALESORDER"), and "unknown" for a name that is no entity. The name can be
// request input (the entity API's path segment reaches ListForUpdate as
// typed), and every new label value is a series kept for the process's life.
func metricEntityLabel(entity string) string {
	if def, ok := entityregistry.Get(entity); ok {
		return def.CanonicalName
	}
	return "unknown"
}

func shouldSampleQueryLog() bool {
	sampleEvery := atomic.LoadUint64(&currentQueryLogSampleEvery)
	if sampleEvery <= 1 {
		return true
	}
	seq := atomic.AddUint64(&queryLogCounter, 1)
	return seq%sampleEvery == 0
}
