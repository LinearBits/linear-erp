package ratelimit

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// apiKeyUserPrefix marks a request authenticated by an API key (the
// session's user is "apikey:<key id>").
const apiKeyUserPrefix = "apikey:"

var apiKeyRateLimitFallback = newKeyedRateLimiter(time.Minute)

// APIKeyRateLimitMiddleware gives each API key its own requests-per-minute
// budget, on top of the per-IP and per-tenant limits: one integration cannot
// use up its tenant's budget. A key with a smaller budget of its own is held to
// that. Requests signed in by a user pass through. A Redis failure falls back
// to an in-memory budget per key.
func APIKeyRateLimitMiddleware(rdb *redis.Client, requestsPerMinute int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			keyID, ok := strings.CutPrefix(tenant.FromContext(r.Context()).UserID, apiKeyUserPrefix)
			if !ok || keyID == "" {
				next.ServeHTTP(w, r)
				return
			}
			limit := apiKeyBudget(requestsPerMinute, platformhttp.APIKeyRequestsPerMinute(r.Context()))
			if limit <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			ctx := logging.WithOperation(r.Context(), "ratelimit", "apikey")
			target := rateLimitTarget{
				policy: "apikey", metricScope: "apikey", key: "rl:apikey:" + keyID,
				tenantID: tenant.FromContext(r.Context()).TenantID, limit: limit,
			}
			if rdb != nil {
				res, err := redisRateCheck(ctx, rdb, target.key, target.limit, time.Minute)
				if err == nil {
					decision := newRedisRateLimitDecision(target, res).
						withStandardHeaders(maxInt(0, target.limit-res.Current), rateLimitResetAt(res.RetryAfter)).
						withRejection("API key rate limit exceeded", map[string]any{"retry_after_seconds": res.RetryAfter, "scope": "apikey"})
					if !decision.allowed {
						rejectRateLimitedRequest(w, r, ctx, decision)
						return
					}
					emitRateLimitHeaders(w, decision)
					next.ServeHTTP(w, r)
					return
				}
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit.apikey"),
					slog.String(logging.FieldFailureStep, "redis_incr"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
					slog.Bool(logging.FieldRetryable, true),
				)
			}
			if !apiKeyRateLimitFallback.allow(target.key, target.limit) {
				rejectRateLimitedRequest(w, r, ctx, newFallbackRateLimitDecision(target, 60).withRejection(
					"API key rate limit exceeded", map[string]any{"retry_after_seconds": 60, "scope": "apikey"}))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// apiKeyBudget is a key's own budget inside the server's; 0 is no limit.
func apiKeyBudget(server, own int) int {
	if own > 0 && (server <= 0 || own < server) {
		return own
	}
	return server
}
