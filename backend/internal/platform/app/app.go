package app

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Application is the top-level container that wires together all infrastructure
// (database, cache, event bus) and domain modules, then exposes them through an
// HTTP server. Create one with [New] and run it with [Application.Start].
type Application struct {
	cfg            platformcfg.Config
	httpServer     *http.Server
	router         http.Handler
	mtlsCertFile   string
	mtlsKeyFile    string
	db             *pgxpool.Pool
	readDB         *pgxpool.Pool
	jobsDB         *pgxpool.Pool
	ownsDBPools    bool
	bypassDB       *pgxpool.Pool
	ownsBypassDB   bool
	dbPool         dbpkg.Pool
	rdb            *redis.Client
	eventBus       *events.Bus
	jobRunner      *jobs.Runner
	closers        []namedCloser
	moduleRegistry *ModuleRegistry
	services       *ModuleServices
	jwtMgr         *platformauth.JWTManager
	handoffStore   *platformauth.HandoffCodeStore
	jobStatuses    func() map[string]string
	operations     *operationsReader
	// draining and wsHubCancel run before the HTTP drain (see shutdown).
	draining    *atomic.Bool
	wsHubCancel context.CancelFunc
}

type namedCloser struct {
	name string
	fn   func(context.Context) error
}

var newApplicationInfra = NewInfra

func configureRepositoryLogging(cfg platformcfg.Config, dbPool *pgxpool.Pool) {
	repository.ConfigureSlowQueryThresholds(
		time.Duration(cfg.DBSlowQueryMs)*time.Millisecond,
		time.Duration(cfg.DBSlowQueryWarnMs)*time.Millisecond,
	)
	repository.ConfigureQueryLogSampling(cfg.DBQueryLogSampleEvery)
	repository.ConfigureQueryLogPool(dbPool, cfg.LogDBPoolStatsOnSlow)
	ctx := logging.RootContext("server", "db_query_config")
	logging.InfraEvent(
		ctx, slog.LevelInfo, "db.config.slow_query_thresholds",
		slog.Int("slow_query_ms", cfg.DBSlowQueryMs),
		slog.Int("slow_query_warn_ms", cfg.DBSlowQueryWarnMs),
		slog.Int("db_query_log_sample_every", cfg.DBQueryLogSampleEvery),
		slog.Bool("db_pool_stats_on_slow", cfg.LogDBPoolStatsOnSlow),
	)
}

// buildShutdownClosers returns the infra closers in execution order. They run
// after the HTTP drain, the job runner stop and module shutdown, and before the
// DB pools close (the WebSocket hub and its Redis subscribers stop before the
// drain): the audit writers drain into the still open DB, then caches and Redis close, and telemetry flushes last so the
// earlier steps are still traced.
func buildShutdownClosers(
	infra *Infra,
	rdb *redis.Client,
	errorTrackerClose func(context.Context) error,
	auditPool *platformaudit.WorkerPool,
	impersonationAuditWriter *platformhttp.ImpersonationAuditWriter,
) []namedCloser {
	closers := []namedCloser{
		{name: "impersonation-audit-writer", fn: func(ctx context.Context) error {
			drainCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return impersonationAuditWriter.Shutdown(drainCtx)
		}},
		{name: "audit-pool", fn: func(ctx context.Context) error {
			drainCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return auditPool.Shutdown(drainCtx)
		}},
		{name: "company-access-cache", fn: func(_ context.Context) error { platformhttp.StopCompanyAccessCache(); return nil }},
		{name: "company-flags-cache", fn: func(_ context.Context) error { features.StopCompanyFlags(); return nil }},
	}
	if rdb != nil {
		closers = append(closers, namedCloser{name: "redis", fn: func(_ context.Context) error { return rdb.Close() }})
	}
	closers = append(closers, namedCloser{name: "error-tracker", fn: errorTrackerClose})
	if infra.LogsClose != nil {
		closers = append(closers, namedCloser{name: "otel-logs", fn: infra.LogsClose})
	}
	return append(closers, namedCloser{name: "tracer", fn: infra.TracerClose})
}
