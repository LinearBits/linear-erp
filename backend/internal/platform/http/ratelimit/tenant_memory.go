package ratelimit

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TenantRateLimitConfig resolves the effective requests-per-minute limit for a
// specific tenant. The default implementation reads the env var
// RATE_LIMIT_TENANT_<TENANT_ID>_RPM; when absent, defaultLimit is used.
// Operators can override per-tenant without a rebuild (GAP-090).
func TenantRateLimitConfig(tenantID string, defaultLimit int) int {
	if tenantID == "" {
		return defaultLimit
	}
	// Normalize tenant ID to a safe env-var component (uppercase, alphanumeric + underscore).
	norm := strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		if r >= 'a' && r <= 'z' {
			return r - 32
		}
		return '_'
	}, tenantID)
	envKey := "RATE_LIMIT_TENANT_" + norm + "_RPM"
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return defaultLimit
}

type TenantRateLimiter struct {
	mu       sync.Mutex
	counters map[string]*rateBucket
	rate     int
	window   time.Duration
	stopCh   chan struct{}
	stopOnce sync.Once
}

const (
	maxTenantRateLimiterBuckets = 50_000
	// tenantRateLimiterPruneInterval controls how often the background sweeper
	// removes expired buckets. Per-request pruning is intentionally avoided so
	// the hot path stays O(1) under the global lock instead of O(n).
	tenantRateLimiterPruneInterval = time.Minute
)

type rateBucket struct {
	count       int
	windowStart time.Time
}

func NewTenantRateLimiter(requestsPerMinute int) *TenantRateLimiter {
	rl := &TenantRateLimiter{
		counters: make(map[string]*rateBucket),
		rate:     requestsPerMinute,
		window:   time.Minute,
		stopCh:   make(chan struct{}),
	}
	rl.startBackgroundPrune()
	return rl
}

// Close stops the background sweeper goroutine. Safe to call multiple times.
func (rl *TenantRateLimiter) Close() {
	if rl == nil {
		return
	}
	rl.stopOnce.Do(func() {
		if rl.stopCh != nil {
			close(rl.stopCh)
		}
	})
}

// startBackgroundPrune sweeps expired buckets on a ticker so the per-request
// path never has to full-scan the map. Call Close() to stop the goroutine.
func (rl *TenantRateLimiter) startBackgroundPrune() {
	ticker := time.NewTicker(tenantRateLimiterPruneInterval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-rl.stopCh:
				return
			case <-ticker.C:
				func() {
					defer logging.Recover(logging.RootContext("ratelimit", "prune"), "ratelimit.tenant_prune")
					rl.mu.Lock()
					defer rl.mu.Unlock()
					rl.pruneBucketsLocked(time.Now())
				}()
			}
		}
	}()
}

func (rl *TenantRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := extractTenantKey(r)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}

		// GAP-090: resolve per-tenant limit (env override or global default).
		effectiveRate := TenantRateLimitConfig(key, rl.rate)

		rl.mu.Lock()
		now := time.Now()
		bucket, exists := rl.counters[key]
		// Lazy expiry: only the accessed bucket is reset when its window has
		// elapsed. A background ticker handles wholesale pruning so the hot
		// path stays O(1) instead of scanning the entire map per request.
		if !exists || now.Sub(bucket.windowStart) > rl.window {
			rl.evictIfAtCapLocked()
			bucket = &rateBucket{windowStart: now}
			rl.counters[key] = bucket
		}

		sharedKey := "tenant_memory:" + key
		current := bucket.count + cluster.HitsElsewhere(sharedKey, rl.window)
		if current > 0 && current >= effectiveRate {
			rl.mu.Unlock()
			// In-memory tenant limiter (per-instance). Use tenant_memory scope to distinguish from Redis tenant limiter in metrics.
			tenantKey := extractTenantKey(r)
			rlKey := fmt.Sprintf("rl:tenant:%s", tenantKey)
			ctx := logging.WithOperation(r.Context(), "ratelimit", "tenant_memory")
			r = r.WithContext(ctx)
			if shouldLogRateLimitReject("tenant_memory", rlKey) {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "http.ratelimit.rejected",
					slog.String("ratelimit_policy", "tenant_memory"),
					slog.String("rate_limit_key_fp", logging.EventID(rlKey)),
					slog.String("tenant_id", tenantKey),
					slog.Int("current", current),
					slog.Int("limit", effectiveRate),
				)
			}
			recordRateLimitRejection(r, tenantKey, "tenant_memory")
			w.Header().Set("Retry-After", "60")
			platformhttp.RespondError(
				w,
				r,
				apperr.RateLimited("Too many requests for this tenant").WithDetails(map[string]any{
					"retry_after_seconds": 60,
					"scope":               "tenant",
				}),
			)
			return
		}

		bucket.count++
		rl.mu.Unlock()
		cluster.CountHit(sharedKey, rl.window)
		next.ServeHTTP(w, r)
	})
}

func (rl *TenantRateLimiter) pruneBucketsLocked(now time.Time) {
	for key, bucket := range rl.counters {
		if now.Sub(bucket.windowStart) > rl.window {
			delete(rl.counters, key)
		}
	}
}

// evictIfAtCapLocked makes room for a new bucket when the map is at capacity by
// evicting the bucket with the oldest windowStart (the one closest to expiry),
// rather than an arbitrary map-iteration entry.
func (rl *TenantRateLimiter) evictIfAtCapLocked() {
	if len(rl.counters) < maxTenantRateLimiterBuckets {
		return
	}
	var oldestKey string
	var oldestStart time.Time
	first := true
	for key, bucket := range rl.counters {
		if first || bucket.windowStart.Before(oldestStart) {
			oldestKey = key
			oldestStart = bucket.windowStart
			first = false
		}
	}
	if !first {
		delete(rl.counters, oldestKey)
	}
}

func extractTenantKey(r *http.Request) string {
	if scope := tenant.FromContext(r.Context()); scope.TenantID != "" {
		return scope.TenantID
	}
	if claims := platformhttp.UserFromContext(r.Context()); claims != nil {
		return claims.TenantID
	}
	return ""
}
