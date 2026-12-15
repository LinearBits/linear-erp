package authcore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	lockoutFailPrefix   = "login:fail:"
	lockoutLockedPrefix = "login:locked:"
)

// LoginLockout tracks failed login attempts and locks the account after N
// failures. It is keyed by the (globally unique) email alone, so trying the
// same account through different hosts or tenants shares one budget. Use Redis
// for multi-instance consistency.
type LoginLockout interface {
	// Check returns ErrAccountLocked if the account is currently locked.
	Check(ctx context.Context, email string) error
	// FailureCount returns recent failed login attempts within the failure window.
	FailureCount(ctx context.Context, email string) int
	// RecordFailure increments the failure count; may set the account locked.
	RecordFailure(ctx context.Context, email string)
	// RecordSuccess clears failure count and lock (call on successful login).
	RecordSuccess(ctx context.Context, email string)
}

// RedisLoginLockout implements LoginLockout using Redis. Failure count resets
// after failureWindow. After maxAttempts failures the account is locked for lockoutDuration.
type RedisLoginLockout struct {
	rdb             *redis.Client
	maxAttempts     int
	failureWindow   time.Duration
	lockoutDuration time.Duration
}

// NewRedisLoginLockout returns a LoginLockout that uses Redis.
func NewRedisLoginLockout(
	rdb *redis.Client,
	maxAttempts int,
	failureWindow, lockoutDuration time.Duration,
) *RedisLoginLockout {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if failureWindow <= 0 {
		failureWindow = 5 * time.Minute
	}
	if lockoutDuration <= 0 {
		lockoutDuration = 15 * time.Minute
	}
	return &RedisLoginLockout{
		rdb:             rdb,
		maxAttempts:     maxAttempts,
		failureWindow:   failureWindow,
		lockoutDuration: lockoutDuration,
	}
}

func (l *RedisLoginLockout) lockoutKey(prefix, email string) string {
	return prefix + email
}

func (l *RedisLoginLockout) Check(ctx context.Context, email string) error {
	if l.rdb == nil {
		// Bug fix (bug 7): fail closed when Redis is unavailable. Returning nil
		// (allowing login) during a Redis outage gives attackers an unlimited
		// brute-force window. Return a generic error instead so the login
		// endpoint rejects attempts while the infra issue is resolved.
		logging.InfraEvent(ctx, slog.LevelError, "auth.lockout: Redis unavailable — login rejected to prevent brute force",
			slog.String("email_hash", logging.EventID(email)),
		)
		return apperr.ServiceUnavailable("authentication service temporarily unavailable; please try again later")
	}
	key := l.lockoutKey(lockoutLockedPrefix, email)
	n, err := l.rdb.Exists(ctx, key).Result()
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "auth.lockout.redis_check_failed",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(email)),
			slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.Check"),
			slog.String(logging.FieldFailureStep, "exists_locked_key"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		// Fail-closed: a transient Redis error must not open a brute-force window.
		// Return ServiceUnavailable instead of the raw Redis error so callers
		// reject the login attempt consistently, matching the nil-rdb path above.
		return apperr.ServiceUnavailable("authentication service temporarily unavailable; please try again later")
	}
	if n == 0 {
		return nil
	}
	// TTL answers -2 for a lock that expired after the EXISTS above.
	ttl := max(l.rdb.TTL(ctx, key).Val(), 0)
	return &AccountLockedError{RetryAfter: ttl}
}

func (l *RedisLoginLockout) FailureCount(ctx context.Context, email string) int {
	if l.rdb == nil {
		return 0
	}
	failKey := l.lockoutKey(lockoutFailPrefix, email)
	count, err := l.rdb.Get(ctx, failKey).Int()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.lockout.redis_failure_count_failed",
				logging.ErrorAttr(err),
				slog.String("email_hash", logging.EventID(email)),
				slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.FailureCount"),
			)
		}
		return 0
	}
	return count
}

// lockoutIncrScript counts one failure and starts the failure window on the
// first one, atomically.
var lockoutIncrScript = redis.NewScript(`
local n = redis.call("INCR", KEYS[1])
if n == 1 or redis.call("PTTL", KEYS[1]) < 0 then
	redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return n`)

func (l *RedisLoginLockout) RecordFailure(ctx context.Context, email string) {
	if l.rdb == nil {
		return
	}
	failKey := l.lockoutKey(lockoutFailPrefix, email)
	lockedKey := l.lockoutKey(lockoutLockedPrefix, email)
	// INCR and the window's EXPIRE in one script: with two calls, a failed
	// EXPIRE (or a crash between them) left a counter that never expired and
	// locked the account on its next mistyped password forever after.
	count, err := lockoutIncrScript.Run(ctx, l.rdb, []string{failKey}, l.failureWindow.Milliseconds()).Int64()
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.lockout.redis_record_failure_failed",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(email)),
			slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.RecordFailure"),
			slog.String(logging.FieldFailureStep, "incr_failure_count"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return
	}
	if count >= int64(l.maxAttempts) {
		if err := l.rdb.Set(ctx, lockedKey, "1", l.lockoutDuration).Err(); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "auth.lockout.redis_set_lock_failed",
				logging.ErrorAttr(err),
				slog.String("email_hash", logging.EventID(email)),
				slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.RecordFailure"),
				slog.String(logging.FieldFailureStep, "set_locked_key"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
		}
		if err := l.rdb.Del(ctx, failKey).Err(); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.lockout.redis_clear_fail_count_failed",
				logging.ErrorAttr(err),
				slog.String("email_hash", logging.EventID(email)),
				slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.RecordFailure"),
				slog.String(logging.FieldFailureStep, "delete_failure_key"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			)
		}
	}
}

func (l *RedisLoginLockout) RecordSuccess(ctx context.Context, email string) {
	if l.rdb == nil {
		return
	}
	failKey := l.lockoutKey(lockoutFailPrefix, email)
	lockedKey := l.lockoutKey(lockoutLockedPrefix, email)
	if err := l.rdb.Del(ctx, failKey, lockedKey).Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.lockout.redis_record_success_failed",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(email)),
			slog.String(logging.FieldFailureLocation, "auth.RedisLoginLockout.RecordSuccess"),
			slog.String(logging.FieldFailureStep, "delete_lockout_keys"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
	}
}

// AccountLockedError is returned when the account is temporarily locked.
type AccountLockedError struct {
	RetryAfter time.Duration
}

func (e *AccountLockedError) Error() string {
	return fmt.Sprintf("account locked, try again after %s", e.RetryAfter.Round(time.Second))
}
