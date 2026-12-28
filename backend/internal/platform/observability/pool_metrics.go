package observability

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var (
	poolAcquired = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_db_pool_acquired_conns",
		Help: "Number of currently acquired connections in the pool",
	})
	poolTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_db_pool_total_conns",
		Help: "Total number of connections in the pool",
	})
	poolIdle = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_db_pool_idle_conns",
		Help: "Number of idle connections in the pool",
	})
	poolMaxConns = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_db_pool_max_conns",
		Help: "Maximum configured connections",
	})
	// poolUtilization is acquired/max (0-1). Alert when > 0.85 (e.g. expr: linearbits_db_pool_utilization > 0.85).
	poolUtilization = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "linearbits_db_pool_utilization",
		Help: "Fraction of pool in use (acquired/max). Alert on high values (e.g. > 0.85).",
	})
	poolAcquireDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "linearbits_db_pool_acquire_duration_seconds",
		Help:    "Time spent acquiring a connection from the pool",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0},
	})
)

// RecordPoolAcquire records the duration of a single pool acquire operation.
func RecordPoolAcquire(d time.Duration) {
	poolAcquireDuration.Observe(d.Seconds())
}

// RegisterPoolMetrics starts a background goroutine that periodically exports
// pgxpool stats as Prometheus gauges. It uses a default 15s collection interval.
// Pass a context that is cancelled on app shutdown so the collector stops gracefully.
func RegisterPoolMetrics(ctx context.Context, pool *pgxpool.Pool) {
	StartPoolMetricsCollector(ctx, pool, 15*time.Second)
}

func StartPoolMetricsCollector(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) {
	safe.Go(ctx, "erp.observability.pool_metrics", func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				stat := pool.Stat()
				acquired := float64(stat.AcquiredConns())
				max := float64(stat.MaxConns())
				poolAcquired.Set(acquired)
				poolTotal.Set(float64(stat.TotalConns()))
				poolIdle.Set(float64(stat.IdleConns()))
				poolMaxConns.Set(max)
				lctx := logging.WithOperation(ctx, "observability", "pool_metrics")
				if max > 0 {
					utilization := acquired / max
					poolUtilization.Set(utilization)
					if utilization > 0.85 {
						logging.InfraEvent(
							lctx, slog.LevelWarn, "observability.db_pool.high_utilization",
							slog.Float64("utilization", utilization),
							slog.Float64("acquired", acquired),
							slog.Float64("max", max),
						)
					}
				} else {
					poolUtilization.Set(0)
				}
				logging.InfraEvent(
					lctx, slog.LevelDebug, "observability.db_pool.heartbeat",
					slog.Float64("acquired", acquired),
					slog.Int64("idle", int64(stat.IdleConns())),
					slog.Int64("total", int64(stat.TotalConns())),
					slog.Float64("max", max),
				)
			}
		}
	})
	startCtx := logging.WithOperation(ctx, "observability", "pool_metrics")
	logging.InfraEvent(
		startCtx, slog.LevelInfo, "observability.db_pool.collector_started",
		slog.Duration("interval", interval),
	)
}
