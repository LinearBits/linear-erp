package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// redisRateCheckResult holds the result of a Redis rate check when Redis succeeds.
type redisRateCheckResult struct {
	Allowed    bool
	Current    int
	RetryAfter int
}

// redisRateCheck increments the Redis counter and checks if the request is within limit.
// When err != nil, the caller should fall back to in-memory rate limiting.
// When err == nil, use result.Allowed, result.Current (for headers/logging), and result.RetryAfter (for Retry-After header).
func redisRateCheck(
	ctx context.Context,
	rdb *redis.Client,
	key string,
	limit int,
	window time.Duration,
) (redisRateCheckResult, error) {
	windowSec := int(window.Seconds())
	current, err := incrementCounter(ctx, rdb, key, windowSec)
	if err != nil {
		logging.LogInfraFailure(ctx, "http.ratelimit.redis_incr_failed", "ratelimit.redisRateCheck", "increment", err)
		return redisRateCheckResult{}, err
	}

	// Pipeline TTL query to avoid multiple roundtrips; check all errors.
	pipe := rdb.Pipeline()
	ttlCmd := pipe.TTL(ctx, key)
	cmds, pipeErr := pipe.Exec(ctx)

	// If pipeline execution fails, return error to trigger fallback.
	if pipeErr != nil {
		err := fmt.Errorf("pipeline exec: %w", pipeErr)
		logging.LogInfraFailure(ctx, "http.ratelimit.redis_pipeline_failed", "ratelimit.redisRateCheck", "pipeline_exec", err)
		return redisRateCheckResult{}, err
	}

	// Check for individual command errors in the pipeline results.
	// In pipelined mode, Exec succeeds even if individual commands fail.
	// K2 hardening: detect individual command errors that would be silently ignored.
	if len(cmds) > 0 && cmds[0].Err() != nil {
		err := fmt.Errorf("ttl command failed: %w", cmds[0].Err())
		logging.LogInfraFailure(ctx, "http.ratelimit.redis_ttl_failed", "ratelimit.redisRateCheck", "ttl", err)
		return redisRateCheckResult{}, err
	}

	// If TTL command itself failed (e.g., key doesn't exist), use window as default.
	ttl, ttlErr := ttlCmd.Result()
	retryAfter := int(ttl.Seconds())
	if ttlErr != nil || retryAfter <= 0 {
		retryAfter = windowSec
	}

	return redisRateCheckResult{
		Allowed:    current <= limit,
		Current:    current,
		RetryAfter: retryAfter,
	}, nil
}

func incrementCounter(ctx context.Context, rdb *redis.Client, key string, windowSec int) (int, error) {
	const lua = `
		local current = redis.call('INCR', KEYS[1])
		if current == 1 then
			redis.call('EXPIRE', KEYS[1], ARGV[1])
		end
		return current
	`
	res, err := rdb.Eval(ctx, lua, []string{key}, windowSec).Result()
	if err != nil {
		logging.LogInfraFailure(ctx, "http.ratelimit.redis_eval_failed", "ratelimit.incrementCounter", "eval", err)
		return 0, err
	}

	// Result can be int64 from Eval
	if i, ok := res.(int64); ok {
		return int(i), nil
	}
	return 0, fmt.Errorf("unexpected increment type: %T", res)
}
