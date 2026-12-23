package app

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Infra holds database, Redis, cache, and event bus. Create with [NewInfra].
type Infra struct {
	DB          *pgxpool.Pool
	ReadDB      *pgxpool.Pool
	JobsDB      *pgxpool.Pool
	RDB         *redis.Client
	DBPool      dbpkg.Pool
	ReadPool    dbpkg.Pool
	JobsPool    dbpkg.Pool
	OwnsDBPools bool
	// BypassDB is the RLS bypass pool (RLS_BYPASS_DATABASE_URL), nil when
	// none is configured. ERP owns it when OwnsBypassDB, even on a host's
	// shared primary pool.
	BypassDB     *pgxpool.Pool
	OwnsBypassDB bool
	Cache        *cache.Store
	EventBus     *events.Bus
	// Cluster reaches the other server processes on this database.
	Cluster     *cluster.Bus
	TracerClose func(context.Context) error
	LogsClose   func(context.Context) error
}

// NewInfra initializes the database pool (with circuit breaker), Redis when
// REDIS_URL is set (fail-closed on parse/ping errors), cache layer, event bus,
// and OpenTelemetry tracer. Returns Infra or error.
func NewInfra(ctx context.Context, cfg platformcfg.Config) (*Infra, error) {
	return newInfraWithOptions(ctx, cfg, nil, false)
}

func newInfraWithOptions(ctx context.Context, cfg platformcfg.Config, sharedDB *pgxpool.Pool, embedded bool) (*Infra, error) {
	tracerShutdown := func(context.Context) error { return nil }
	if !embedded {
		var err error
		tracerShutdown, err = initTracerShutdown(ctx, cfg)
		if err != nil {
			logging.LogInfraFailure(ctx, "infra.init.tracer_failed", "app.NewInfra", "init_tracer_shutdown", err)
			return nil, err
		}
	}

	var err error
	var dbInfra *databaseInfra
	ownsDB := sharedDB == nil
	if sharedDB != nil {
		dbInfra, err = buildSharedDatabaseInfra(ctx, cfg, sharedDB)
	} else {
		dbInfra, err = buildDatabaseInfra(ctx, cfg)
	}
	if err != nil {
		logging.LogInfraFailure(ctx, "infra.init.database_failed", "app.NewInfra", "build_database_infra", err)
		return nil, err
	}
	rdb, redisBreaker, err := buildRedisClient(ctx, cfg)
	if err != nil {
		dbInfra.closeBypass()
		if ownsDB {
			dbInfra.Primary.Close()
			if dbInfra.Read != dbInfra.Primary {
				dbInfra.Read.Close()
			}
			if dbInfra.Jobs != dbInfra.Primary {
				dbInfra.Jobs.Close()
			}
		}
		logging.LogInfraFailure(ctx, "infra.init.redis_failed", "app.NewInfra", "build_redis_client", err)
		return nil, err
	}

	cacheStore := cache.New(rdb)
	if redisBreaker != nil {
		cacheStore.Configure(cache.WithCircuitBreaker(redisBreaker))
	}

	return &Infra{
		DB:           dbInfra.Primary,
		ReadDB:       dbInfra.Read,
		JobsDB:       dbInfra.Jobs,
		RDB:          rdb,
		DBPool:       dbInfra.PrimaryPool,
		ReadPool:     dbInfra.ReadPool,
		JobsPool:     dbInfra.JobsPool,
		OwnsDBPools:  ownsDB,
		BypassDB:     dbInfra.Bypass,
		OwnsBypassDB: dbInfra.OwnsBypass,
		Cache:        cacheStore,
		EventBus:     events.NewBus(),
		Cluster:      cluster.New(rdb, dbInfra.Primary),
		TracerClose:  tracerShutdown,
		LogsClose:    func(context.Context) error { return nil },
	}, nil
}
