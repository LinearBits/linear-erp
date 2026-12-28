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

	sharedratelimit "github.com/LinearBits/linear-bits/shared/ratelimit"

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

// TenantRateLimiter enforces bounded per-tenant request windows using
// shared/ratelimit.Table with LRU eviction and zero background goroutines.
type TenantRateLimiter struct {
	mu       sync.Mutex
	counters *sharedratelimit.Table[*rateBucket]
	rate     int
	window   time.Duration
}

const maxTenantRateLimiterBuckets = 50_000

type rateBucket struct {
	count       int
	windowStart time.Time
}

func NewTenantRateLimiter(requestsPerMinute int) *TenantRateLimiter {
	return &TenantRateLimiter{
		counters: sharedratelimit.NewTable[*rateBucket](maxTenantRateLimiterBuckets),
		rate:     requestsPerMinute,
		window:   time.Minute,
	}
}

// Close is retained as an idempotent no-op now that TenantRateLimiter uses
// bounded LRU eviction with no background sweeper goroutine.
func (rl *TenantRateLimiter) Close() {}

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
		bucket := rl.counters.Get(key, func() *rateBucket {
			return &rateBucket{windowStart: now}
		})
		if now.Sub(bucket.windowStart) > rl.window {
			bucket.count = 0
			bucket.windowStart = now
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

func extractTenantKey(r *http.Request) string {
	if scope := tenant.FromContext(r.Context()); scope.TenantID != "" {
		return scope.TenantID
	}
	if claims := platformhttp.UserFromContext(r.Context()); claims != nil {
		return claims.TenantID
	}
	return ""
}
