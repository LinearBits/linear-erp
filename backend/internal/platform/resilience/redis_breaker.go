package resilience

import (
	"context"
	"errors"
	"strings"

	"github.com/redis/go-redis/v9"
)

// RedisBreakerHook implements redis.Hook to route Redis commands through a CircuitBreaker.
type RedisBreakerHook struct {
	cb *CircuitBreaker
}

// Ensure RedisBreakerHook implements redis.Hook.
var _ redis.Hook = (*RedisBreakerHook)(nil)

// NewRedisBreakerHook creates a new redis.Hook wrapped with the given CircuitBreaker.
func NewRedisBreakerHook(cb *CircuitBreaker) *RedisBreakerHook {
	return &RedisBreakerHook{cb: cb}
}

// redisAnswered reports an error that is Redis answering rather than Redis
// failing, which the breaker must not count: a miss (redis.Nil), the
// maint_notifications handshake an older server does not know, and NOSCRIPT,
// the reply to the first EVALSHA of each script after a Redis restart (the
// client then sends the script; counted, a restart opened the breaker).
func redisAnswered(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, redis.Nil) {
		return true
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "NOSCRIPT") ||
		(strings.Contains(msg, "unknown subcommand") && strings.Contains(msg, "maint_notifications"))
}

// DialHook returns the next dial hook unchanged.
func (h *RedisBreakerHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

// ProcessHook wraps redis commands in the circuit breaker.
func (h *RedisBreakerHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		var err error
		cbErr := h.cb.Execute(ctx, func(ctx context.Context) error {
			err = next(ctx, cmd)
			if redisAnswered(err) {
				return nil
			}
			return err
		})
		// If the hook executed but returned redis.Nil, return redis.Nil
		if errors.Is(err, redis.Nil) {
			return redis.Nil
		}
		// If the circuit breaker is open or threw another breaker-specific error, return that
		if cbErr != nil {
			return cbErr
		}
		return err
	}
}

// ProcessPipelineHook wraps pipeline commands in the circuit breaker.
func (h *RedisBreakerHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		var err error
		cbErr := h.cb.Execute(ctx, func(ctx context.Context) error {
			err = next(ctx, cmds)
			if redisAnswered(err) {
				return nil
			}
			return err
		})
		if errors.Is(err, redis.Nil) {
			return redis.Nil
		}
		if cbErr != nil {
			return cbErr
		}
		return err
	}
}
