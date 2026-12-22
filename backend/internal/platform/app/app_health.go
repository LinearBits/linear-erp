package app

import (
	"context"
	"io/fs"
	"net/http"
	"sync/atomic"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	readinessAuditBacklogThresholdRatio = 0.80
	readinessAuditDropRatioThreshold    = 0.02
)

// registerHealthChecksWithMode mounts health, readiness, worker stats,
// startup, version, and metrics endpoints.
func registerHealthChecksWithMode(
	router chi.Router,
	db *pgxpool.Pool,
	rdb *redis.Client,
	jobHealth *jobs.JobHealthStore,
	auditPool *audit.WorkerPool,
	migrations fs.FS,
	jobStatuses func() map[string]string,
	operations *operationsReader,
	draining *atomic.Bool,
	metricsToken string,
	embedded bool,
) {
	if !embedded {
		// Liveness: process-only (no DB). Railway probes /healthz.
		live := platformhttp.HealthHandler(db)
		router.Get("/healthz", live)
		router.Head("/healthz", live)
		router.Get("/health", live)
		router.Head("/health", live)
		router.Get("/api/health", live)
		router.Head("/api/health", live)
		platformhttp.RegisterReadinessCheck("audit_drop_ratio", func(ctx context.Context) string {
			stats := auditPool.Stats()
			if stats.DropRatio > readinessAuditDropRatioThreshold {
				return "degraded"
			}
			return "ok"
		})

		platformhttp.RegisterReadinessCheck("audit_backlog", func(ctx context.Context) string {
			stats := auditPool.Stats()
			backlogRatio := 0.0
			if stats.QueueCapacity > 0 {
				backlogRatio = float64(stats.QueueDepth) / float64(stats.QueueCapacity)
			}
			if backlogRatio >= readinessAuditBacklogThresholdRatio {
				return "degraded"
			}
			return "ok"
		})

		checks := platformhttp.ReadinessHandler(db, rdb, jobStatuses, nil)
		ready := func(w http.ResponseWriter, r *http.Request) {
			if draining.Load() {
				platformhttp.RespondJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "draining"})
				return
			}
			checks(w, r)
		}
		router.Get("/readyz", ready)
		router.Head("/readyz", ready)
	}

	ops := platformhttp.InternalOpsMiddleware(metricsToken)
	router.With(ops).Get("/workerz", platformhttp.WorkerStatsHandler(func(ctx context.Context) map[string]any {
		stats := auditPool.Stats()
		jobs := map[string]string{}
		if jobHealth != nil {
			jobs = jobHealth.Statuses()
		}
		if jobStatuses != nil {
			for name, status := range jobStatuses() {
				if _, ok := jobs[name]; !ok {
					jobs[name] = status
				}
			}
		}
		pool := map[string]any{}
		if db != nil {
			stat := db.Stat()
			pool = map[string]any{
				"max_conns":   stat.MaxConns(),
				"total_conns": stat.TotalConns(),
				"idle_conns":  stat.IdleConns(),
				"acquired":    stat.AcquiredConns(),
			}
		}
		return map[string]any{
			"jobs": jobs,
			"pool": pool,
			"audit": map[string]any{
				"submitted":      stats.Submitted,
				"dropped":        stats.Dropped,
				"written":        stats.Written,
				"failed":         stats.Failed,
				"queue_depth":    stats.QueueDepth,
				"queue_capacity": stats.QueueCapacity,
				"drop_ratio":     stats.DropRatio,
			},
			"operations": operations.read(ctx),
		}
	}))
	router.With(ops).Get("/startupz", platformhttp.StartupHandler(db, migrations))
	if !embedded {
		router.With(ops).Get("/version", platformhttp.VersionHandler())
		router.With(ops).Handle("/metrics", observability.MetricsHandler())
	}
}
