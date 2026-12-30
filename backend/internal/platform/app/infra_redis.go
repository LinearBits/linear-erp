package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/redislog"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func buildRedisClient(ctx context.Context, cfg platformcfg.Config) (*redis.Client, *resilience.CircuitBreaker, error) {
	if cfg.RedisURL == "" {
		if cfg.RedisRequired {
			return nil, nil, fmt.Errorf("REDIS_REQUIRED is true but REDIS_URL is empty")
		}
		return nil, nil, nil
	}

	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}

	if opts.DialTimeout == 0 {
		opts.DialTimeout = 5 * time.Second
	}
	if opts.ReadTimeout == 0 {
		opts.ReadTimeout = 3 * time.Second
	}
	if opts.WriteTimeout == 0 {
		opts.WriteTimeout = 3 * time.Second
	}
	if opts.PoolSize == 0 {
		opts.PoolSize = 32
	}
	if opts.PoolTimeout == 0 {
		opts.PoolTimeout = 4 * time.Second
	}
	if opts.MinIdleConns == 0 {
		opts.MinIdleConns = 4
	}
	if opts.ConnMaxIdleTime == 0 {
		opts.ConnMaxIdleTime = 5 * time.Minute
	}
	// Garnet does not implement Redis 8+'s CLIENT MAINT_NOTIFICATIONS subcommand;
	// disable auto-probing to avoid spurious boot warnings.
	opts.MaintNotificationsConfig = &maintnotifications.Config{
		Mode: maintnotifications.ModeDisabled,
	}

	rdb := redis.NewClient(opts)
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		Name:             "redis",
		MaxFailures:      5,
		ResetTimeout:     30 * time.Second,
		HalfOpenMaxCalls: 1,
	})
	rdb.AddHook(resilience.NewRedisBreakerHook(cb))
	rdb.AddHook(redislog.NewLoggingHook())
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, nil, fmt.Errorf("redis ping failed: %w", err)
	}

	rctx := logging.WithOperation(ctx, "server", "redis")
	logging.InfraEvent(
		rctx, slog.LevelInfo, "infra.redis.connected",
		slog.String("addr", opts.Addr),
	)
	return rdb, cb, nil
}
