package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

// Default cache tunables.
const (
	defaultOfflineWindow  = 5 * time.Second
	defaultReadOnlyTTL    = ReadOnlyTTL
	defaultRedisOpTimeout = 3 * time.Second
)

// config holds per-environment-tunable cache parameters. All fields default to
// the package constants.
type config struct {
	offlineWindow  time.Duration
	readOnlyTTL    time.Duration
	redisOpTimeout time.Duration
}

func defaultConfig() config {
	return config{
		offlineWindow:  defaultOfflineWindow,
		readOnlyTTL:    defaultReadOnlyTTL,
		redisOpTimeout: defaultRedisOpTimeout,
	}
}

// WithCircuitBreaker wraps Redis Get/Set/Invalidate calls with a circuit breaker.
func WithCircuitBreaker(cb *resilience.CircuitBreaker) func(*Store) {
	return func(s *Store) {
		if cb != nil {
			s.breaker = cb
		}
	}
}

func (s *Store) redisContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if s == nil || s.cfg.redisOpTimeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, s.cfg.redisOpTimeout)
}

func (s *Store) executeRedis(ctx context.Context, fn func(context.Context) error) error {
	if s == nil || s.breaker == nil {
		return fn(ctx)
	}
	return s.breaker.Execute(ctx, fn)
}

// Store is a generic cache-aside wrapper around Redis.
type Store struct {
	rdb          *redis.Client
	offlineUntil atomic.Int64 // Unix nano timestamp until which we bypass Redis
	cfg          config
	sf           singleflight.Group
	breaker      *resilience.CircuitBreaker
}

// These scripts require the item and fence keys to be on one Redis node. The
// deployed Railway Redis topology is standalone; a future clustered topology
// must co-locate both keys before using the same multi-key scripts.
var fencedTokenScript = redis.NewScript(`
local current = redis.call("GET", KEYS[2])
if current then
  redis.call("PEXPIRE", KEYS[2], ARGV[2])
  return current
end
redis.call("SET", KEYS[2], ARGV[1], "PX", ARGV[2])
redis.call("DEL", KEYS[1])
return ARGV[1]
`)

var fencedSetScript = redis.NewScript(`
local current = redis.call("GET", KEYS[2])
if not current or current ~= ARGV[1] then
  return 0
end
if tonumber(ARGV[3]) > 0 then
  redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
else
  redis.call("SET", KEYS[1], ARGV[2])
end
redis.call("PEXPIRE", KEYS[2], ARGV[4])
return 1
`)

var fencedInvalidateScript = redis.NewScript(`
redis.call("SET", KEYS[2], ARGV[1], "PX", ARGV[2])
redis.call("DEL", KEYS[1])
return 1
`)

// A fence token outlives its cached item by this grace period to avoid needless
// token churn. Correctness does not depend on the grace duration: CAS rejects a
// missing token, and reinitialization uses a non-colliding random token.
const cacheFenceGracePeriod = 5 * time.Minute

func (s *Store) markOffline() {
	if s == nil {
		return
	}
	s.offlineUntil.Store(time.Now().Add(s.cfg.offlineWindow).UnixNano())
}

// markOfflineAfter is markOffline for a failed Redis call, unless the failure
// was the caller's own context ending: a client that went away says nothing
// about Redis, and taking the cache out of use for every request on the
// instance would follow from one aborted request.
func (s *Store) markOfflineAfter(ctx context.Context) {
	if ctx != nil && ctx.Err() != nil {
		return
	}
	s.markOffline()
}

func (s *Store) isOffline() bool {
	if s == nil {
		return true
	}
	until := s.offlineUntil.Load()
	if until == 0 {
		return false
	}
	if time.Now().UnixNano() > until {
		s.offlineUntil.Store(0)
		return false
	}
	return true
}

// New creates a new cache store. If rdb is nil, all operations are no-ops
// (graceful degradation when Redis is unavailable).
func New(rdb *redis.Client) *Store {
	return &Store{rdb: rdb, cfg: defaultConfig()}
}

// Configure applies store-level options (e.g. circuit breaker) after construction.
func (s *Store) Configure(opts ...func(*Store)) *Store {
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// Get retrieves a cached value by key and deserializes it into T.
// Returns (value, true) on cache hit, (zero, false) on miss or error.
func Get[T any](ctx context.Context, s *Store, key string) (T, bool) {
	var zero T
	if s == nil || s.rdb == nil || s.isOffline() {
		return zero, false
	}

	bucket := keyBucket(key)
	var data []byte
	var err error
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if execErr := s.executeRedis(opCtx, func(ctx context.Context) error {
		data, err = s.rdb.Get(ctx, key).Bytes()
		if errors.Is(err, redis.Nil) {
			return nil
		}
		return err
	}); execErr != nil {
		if errors.Is(execErr, resilience.ErrCircuitOpen) {
			s.markOffline()
		}
		RecordCacheError(bucket)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.get.error",
			logging.ErrorAttr(execErr),
			slog.String("cache_bucket", bucket),
			slog.String(logging.FieldFailureLocation, "cache.Get"),
			slog.String(logging.FieldFailureStep, "execute_redis_get"),
		)
		logging.InfraEvent(
			ctx, slog.LevelDebug, "cache.get.miss",
			slog.String("cache_bucket", bucket),
			slog.String("reason", "breaker_or_error"),
		)
		return zero, false
	}
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			s.markOfflineAfter(ctx)
			RecordCacheError(bucket)
			logging.InfraEvent(
				ctx, slog.LevelWarn, "cache.get.error",
				logging.ErrorAttr(err),
				slog.String("cache_bucket", bucket),
				slog.String(logging.FieldFailureLocation, "cache.Get"),
				slog.String(logging.FieldFailureStep, "redis_get"),
			)
		} else {
			RecordCacheMiss(bucket)
		}
		logging.InfraEvent(
			ctx, slog.LevelDebug, "cache.get.miss",
			slog.String("cache_bucket", bucket),
		)
		return zero, false
	}

	var val T
	if err := json.Unmarshal(data, &val); err != nil {
		RecordCacheError(bucket)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.unmarshal.error",
			slog.String("cache_bucket", bucket),
			logging.ErrorAttr(err),
		)
		return zero, false
	}
	RecordCacheHit(bucket)
	logging.InfraEvent(
		ctx, slog.LevelDebug, "cache.get.hit",
		slog.String("cache_bucket", bucket),
	)
	return val, true
}

// Set serializes value and stores it with the given TTL.
func Set[T any](ctx context.Context, s *Store, key string, value T, ttl time.Duration) {
	if s == nil || s.rdb == nil || s.isOffline() {
		return
	}

	data, err := json.Marshal(value)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.marshal.error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
		return
	}

	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if err := s.executeRedis(opCtx, func(ctx context.Context) error {
		return s.rdb.Set(ctx, key, data, ttl).Err()
	}); err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.set.error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
	}
}

// Invalidate removes a key from the cache. The Del is routed through the circuit
// breaker and the per-op timeout (like Get/Set), so a degraded/hung Redis fails
// fast and trips the breaker instead of blocking the caller on the raw context.
// It is sent while the store is marked offline too: a skipped delete would let
// the stale entry be read once the offline window ends.
func (s *Store) Invalidate(ctx context.Context, key string) {
	if s == nil || s.rdb == nil {
		return
	}
	opCtx, cancel := s.redisContext(ctx)
	defer cancel()
	if err := s.executeRedis(opCtx, func(ctx context.Context) error {
		return s.rdb.Del(ctx, key).Err()
	}); err != nil {
		s.markOfflineAfter(ctx)
		logging.InfraEvent(
			ctx, slog.LevelWarn, "cache.invalidate.error",
			slog.String("cache_bucket", keyBucket(key)),
			logging.ErrorAttr(err),
		)
	}
}
