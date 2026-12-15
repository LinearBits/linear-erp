// Package commands provides idempotency-key handling for command dispatch.
// When a command implements IdempotentCommand, the middleware prevents duplicate
// execution within a configurable window using Redis as the dedup store.
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// processingSentinel marks an in-flight command. A completed command instead
// stores a JSON envelope of its result, so a duplicate dispatch can be told
// apart: "still running" (conflict) vs "already done" (replay the result).
const processingSentinel = "\x00processing"

// idemResult is the stored envelope for a completed command's result.
type idemResult struct {
	Result json.RawMessage `json:"result"`
}

// IdempotentCommand is an optional interface a Command may implement to opt in
// to idempotency-key deduplication. The IdempotencyKey must be a stable,
// caller-generated value (e.g. a UUID generated on the client before the first
// attempt) that remains constant across retries.
type IdempotentCommand interface {
	Command
	// IdempotencyKey returns the caller-supplied deduplication key.
	// If it returns "", idempotency checking is skipped for this invocation.
	IdempotencyKey() string
}

// IdempotencyMiddleware prevents duplicate execution of commands that implement
// [IdempotentCommand]. It records the first successful dispatch in Redis under a
// TTL-based key; subsequent dispatches with the same key within the TTL window
// return the cached result without re-executing the handler.
//
// rdb: Redis client (nil disables dedup).
// keyPrefix: Redis key namespace (e.g. "cmd:idem").
// ttl: How long to hold idempotency records (e.g. 24 * time.Hour).
func IdempotencyMiddleware(rdb *redis.Client, keyPrefix string, ttl time.Duration) Middleware {
	if rdb == nil {
		// Redis not available: passthrough.
		return func(next func(context.Context, Command) (any, error)) func(context.Context, Command) (any, error) {
			return next
		}
	}
	if keyPrefix == "" {
		keyPrefix = "cmd:idem"
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return func(next func(context.Context, Command) (any, error)) func(context.Context, Command) (any, error) {
		return func(ctx context.Context, cmd Command) (any, error) {
			ic, ok := cmd.(IdempotentCommand)
			if !ok {
				// Command doesn't opt in → pass through.
				return next(ctx, cmd)
			}
			key := ic.IdempotencyKey()
			if key == "" {
				return next(ctx, cmd)
			}

			redisKey := fmt.Sprintf("%s:%s:%s", keyPrefix, cmd.Name(), key)

			// Try to set the key only if it doesn't exist (SET NX EX).
			_, err := rdb.SetArgs(ctx, redisKey, processingSentinel, redis.SetArgs{
				Mode: "NX",
				TTL:  ttl,
			}).Result()
			set := true
			if errors.Is(err, redis.Nil) {
				set = false
			} else if err != nil {
				// Redis error: fail closed to avoid duplicate side effects.
				logging.InfraEvent(
					ctx, slog.LevelError, "commands.idempotency.redis_set_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "commands.IdempotencyMiddleware"),
					slog.String(logging.FieldFailureStep, "set_nx"),
					slog.String("command", cmd.Name()),
				)
				return nil, fmt.Errorf("idempotency store unavailable: %w", err)
			}
			if !set {
				// Key already exists → either the original is still in-flight, or it
				// completed and we should REPLAY its result rather than returning an
				// error indistinguishable from a real failure (which drives clients to
				// double-submit money operations).
				stored, getErr := rdb.Get(ctx, redisKey).Result()
				if getErr != nil && !errors.Is(getErr, redis.Nil) {
					logging.InfraEvent(
						ctx, slog.LevelError, "commands.idempotency.redis_get_failed",
						logging.ErrorAttr(getErr),
						slog.String(logging.FieldFailureLocation, "commands.IdempotencyMiddleware"),
						slog.String(logging.FieldFailureStep, "get"),
						slog.String("command", cmd.Name()),
					)
				}
				if getErr != nil || stored == processingSentinel {
					return nil, fmt.Errorf("duplicate request: command %q with idempotency key %q already in-flight", cmd.Name(), key)
				}
				var env idemResult
				if json.Unmarshal([]byte(stored), &env) == nil {
					// NOTE: replayed results are returned as json.RawMessage, not the
					// original concrete type. Commands wired through this middleware must
					// tolerate that on the duplicate-dispatch path.
					return env.Result, nil
				}
				return nil, fmt.Errorf("duplicate request: command %q with idempotency key %q already processed", cmd.Name(), key)
			}

			// Key was set → first execution; run handler. A success flag + defer
			// guarantees the key is released on error OR panic (otherwise a panicked
			// handler would leak the "processing" key and block all retries for the
			// full TTL window).
			success := false
			defer func() {
				if !success {
					// Detached context so cleanup still runs if ctx was canceled.
					_ = rdb.Del(context.WithoutCancel(ctx), redisKey)
				}
			}()
			res, execErr := next(ctx, cmd)
			if execErr != nil {
				return res, execErr
			}
			// Persist the result so a later duplicate dispatch replays it. Keep the
			// remaining TTL. Marshal failure is non-fatal: leave the sentinel, which
			// the defer will clear, so the operation simply isn't deduped on replay.
			if payload, mErr := json.Marshal(res); mErr == nil {
				if env, eErr := json.Marshal(idemResult{Result: payload}); eErr == nil {
					if rdb.Set(context.WithoutCancel(ctx), redisKey, env, ttl).Err() == nil {
						success = true
					}
				}
			}
			// If the result could not be cached, success stays false and the defer
			// clears the key so retries are not blocked (the command did run, but it
			// simply won't be deduped — fail-open, consistent with the Redis-error path).
			return res, execErr
		}
	}
}
