package resilience

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// slidingWindowScript is a Redis Lua script that implements a sliding window
// rate limiter. It atomically:
//  1. Removes all timestamps older than the window
//  2. Counts remaining entries
//  3. Adds the current timestamp if within the limit
//  4. Sets the key TTL
//
// KEYS[1] = the rate limit key (sorted set)
// ARGV[1] = current timestamp in microseconds (the score)
// ARGV[2] = window duration in microseconds
// ARGV[3] = limit (max allowed requests per window)
// ARGV[4] = TTL in seconds for the key
//
// The member is the timestamp plus the count before the add, so two hits in the
// same microsecond are two entries instead of one overwriting the other.
//
// Returns 1 if the request is allowed, 0 if rate-limited.
var slidingWindowScript = redis.NewScript(`
local key      = KEYS[1]
local now      = tonumber(ARGV[1])
local window   = tonumber(ARGV[2])
local limit    = tonumber(ARGV[3])
local ttl      = tonumber(ARGV[4])
local oldest   = now - window
redis.call('ZREMRANGEBYSCORE', key, '-inf', oldest)
local count = redis.call('ZCARD', key)
if count < limit then
    redis.call('ZADD', key, now, ARGV[1] .. ':' .. count)
    redis.call('EXPIRE', key, ttl)
    return 1
end
redis.call('EXPIRE', key, ttl)
return 0
`)

// RateLimiter defines the interface for checking and enforcing limits.
type RateLimiter interface {
	// Allow checks if the incremented count for the key is within the limit.
	// Returns true if allowed, false if limited, and the current balance/limit info.
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// DistributedRateLimiter implements RateLimiter using Redis with an in-memory fallback.
type DistributedRateLimiter struct {
	rdb    *redis.Client
	backup *InMemoryRateLimiter
}

// NewRateLimiter creates a new distributed rate limiter.
func NewRateLimiter(rdb *redis.Client) *DistributedRateLimiter {
	return &DistributedRateLimiter{
		rdb:    rdb,
		backup: NewInMemoryRateLimiter(),
	}
}

// Stop shuts down the backup in-memory rate limiter's eviction goroutine.
// Call this when the DistributedRateLimiter is no longer needed.
func (d *DistributedRateLimiter) Stop() {
	d.backup.Stop()
}

// Allow checks the limit for a given key. It uses Redis by default,
// but falls back to in-memory tracking if Redis is unavailable.
//
// The Redis implementation uses a sliding window via a Lua script (ZADD +
// ZREMRANGEBYSCORE + ZCARD) so boundary-burst attacks cannot double the
// effective request rate the way a fixed-window counter would allow.
func (d *DistributedRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	allowed, err := d.TryAllow(ctx, key, limit, window)
	if err == nil {
		return allowed, nil
	}
	logging.InfraEvent(
		ctx, slog.LevelWarn, "resilience.rate_limiter.redis_error",
		logging.ErrorAttr(err),
		slog.String("key", key),
	)
	// Fail CLOSED for auth-sensitive keys (login/mfa/auth/password/token, e.g. the
	// "auth:change_password:<user>" key built by the auth module) during Redis
	// outages: returning allowed=false makes the caller deny the request so an
	// outage cannot be used to bypass brute-force/abuse protection on the most
	// security-critical paths.
	if isAuthRateLimitKey(key) {
		return false, nil
	}
	// For non-auth endpoints, degrade gracefully to per-instance in-memory
	// limiting rather than denying legitimate traffic during a Redis outage.
	return d.backup.Allow(ctx, key, limit, window)
}

// TryAllow is Allow without the outage handling: a Redis error is returned so
// a caller with its own durable fallback can tell "refused" from "unknown".
// Without Redis configured it uses the in-memory limiter.
func (d *DistributedRateLimiter) TryAllow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	if d.rdb == nil {
		return d.backup.Allow(ctx, key, limit, window)
	}

	fullKey := fmt.Sprintf("rl:%s", key)
	nowMicros := time.Now().UnixMicro()
	windowMicros := window.Microseconds()
	if windowMicros <= 0 {
		windowMicros = 1
	}
	// TTL = window + 1s to ensure the sorted set outlives the window so
	// in-flight requests near the boundary are still counted.
	ttlSecs := int64(window.Seconds()) + 1

	result, err := slidingWindowScript.Run(
		ctx, d.rdb,
		[]string{fullKey},
		nowMicros, windowMicros, limit, ttlSecs,
	).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

// Count returns how many hits the key has recorded inside the window without
// recording a new one, so callers can throttle on failures only.
func (d *DistributedRateLimiter) Count(ctx context.Context, key string, window time.Duration) (int, error) {
	if d.rdb == nil {
		return d.backup.Count(ctx, key, window)
	}
	fullKey := fmt.Sprintf("rl:%s", key)
	oldest := time.Now().UnixMicro() - window.Microseconds()
	if err := d.rdb.ZRemRangeByScore(ctx, fullKey, "-inf", fmt.Sprintf("%d", oldest)).Err(); err != nil {
		if isAuthRateLimitKey(key) {
			return 0, err
		}
		return d.backup.Count(ctx, key, window)
	}
	n, err := d.rdb.ZCard(ctx, fullKey).Result()
	if err != nil {
		if isAuthRateLimitKey(key) {
			return 0, err
		}
		return d.backup.Count(ctx, key, window)
	}
	return int(n), nil
}

func isAuthRateLimitKey(key string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	return strings.Contains(lk, "login") ||
		strings.Contains(lk, "mfa") ||
		strings.Contains(lk, "auth") ||
		strings.Contains(lk, "password") ||
		strings.Contains(lk, "token")
}

const inMemoryRateLimiterMaxKeys = 50_000

// inMemoryEvictInterval controls how often the background goroutine sweeps
// expired entries. A 30-second interval is a reasonable balance between
// memory reclamation and CPU overhead.
const inMemoryEvictInterval = 30 * time.Second

// InMemoryRateLimiter is a simple thread-safe in-memory rate limiter.
// Expired-key eviction runs in a background goroutine so the hot Allow path
// is never blocked by a full map scan.
type InMemoryRateLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	windows map[string]time.Duration
	stop    chan struct{}
	stopped sync.Once
}

// NewInMemoryRateLimiter creates a new InMemoryRateLimiter and starts a
// background goroutine that periodically evicts expired entries.
// Call Stop() when the limiter is no longer needed.
func NewInMemoryRateLimiter() *InMemoryRateLimiter {
	l := &InMemoryRateLimiter{
		buckets: make(map[string][]time.Time),
		windows: make(map[string]time.Duration),
		stop:    make(chan struct{}),
	}
	safe.GoFunc("erp.resilience.rate_limiter.evict", l.evictLoop)
	return l
}

// Stop shuts down the background eviction goroutine.
func (i *InMemoryRateLimiter) Stop() {
	i.stopped.Do(func() { close(i.stop) })
}

// evictLoop runs in a background goroutine and periodically removes expired
// entries from all buckets so the hot Allow path stays O(1) amortised.
// It uses a conservative TTL of 5 minutes so that entries are guaranteed to
// be gone well after any realistic window expires.
func (i *InMemoryRateLimiter) evictLoop() {
	ticker := time.NewTicker(inMemoryEvictInterval)
	defer ticker.Stop()
	for {
		select {
		case <-i.stop:
			return
		case now := <-ticker.C:
			// Evict with each key's own window: a fixed horizon shorter than
			// the window (e.g. 15-minute lockouts) silently shortened it.
			i.mu.Lock()
			for k, entries := range i.buckets {
				cutoff := now.Add(-i.windows[k])
				var alive []time.Time
				for _, t := range entries {
					if t.After(cutoff) {
						alive = append(alive, t)
					}
				}
				if len(alive) == 0 {
					delete(i.buckets, k)
					delete(i.windows, k)
				} else {
					i.buckets[k] = alive
				}
			}
			i.mu.Unlock()
		}
	}
}

func (i *InMemoryRateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	now := time.Now()
	entries := i.buckets[key]

	var valid []time.Time
	for _, t := range entries {
		if now.Sub(t) < window {
			valid = append(valid, t)
		}
	}

	if len(valid)+cluster.HitsElsewhere(sharedKey(key), window) >= limit {
		i.buckets[key] = valid
		return false, nil
	}

	// If the map is at capacity and the background eviction hasn't freed space
	// yet, reject new keys to protect memory. Existing keys are still allowed
	// to proceed (the early return above handles them).
	if _, exists := i.buckets[key]; !exists && len(i.buckets) >= inMemoryRateLimiterMaxKeys {
		return false, nil
	}

	valid = append(valid, now)
	i.buckets[key] = valid
	if window > i.windows[key] {
		i.windows[key] = window
	}
	cluster.CountHit(sharedKey(key), window)
	return true, nil
}

func sharedKey(key string) string { return "limiter:" + key }

// Count returns the hits recorded for key inside window without adding one.
func (i *InMemoryRateLimiter) Count(_ context.Context, key string, window time.Duration) (int, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	now := time.Now()
	n := 0
	for _, t := range i.buckets[key] {
		if now.Sub(t) < window {
			n++
		}
	}
	return n + cluster.HitsElsewhere(sharedKey(key), window), nil
}
