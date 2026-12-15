package ratelimit

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PluginRateLimitMiddleware returns per-plugin rate limiting based on the
// plugin ID extracted from the request context. The limit is expressed as
// requests per window (e.g. 100 req/min per plugin per tenant).
//
// Key format: "ratelimit:plugin:{tenantID}:{pluginID}"
// Uses the Redis fixed-window counter shared by the other limiters.
//
// pluginIDFn extracts the plugin ID from the request; typically reads a
// path variable or a custom header ("X-Plugin-ID"). If it returns "" the
// middleware is a no-op for that request.
func PluginRateLimitMiddleware(rdb *redis.Client, requestsPerWindow int, window time.Duration, pluginIDFn func(r *http.Request) string) func(http.Handler) http.Handler {
	if rdb == nil || requestsPerWindow <= 0 {
		// Disabled: return identity middleware.
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pluginID := pluginIDFn(r)
			if pluginID == "" {
				next.ServeHTTP(w, r)
				return
			}

			tenantID := tenant.FromContext(r.Context()).TenantID
			if tenantID == "" {
				next.ServeHTTP(w, r)
				return
			}

			key := fmt.Sprintf("ratelimit:plugin:%s:%s", tenantID, pluginID)

			// The shared fixed-window counter: its window starts at the first
			// request and is not pushed back by later ones.
			res, err := redisRateCheck(r.Context(), rdb, key, requestsPerWindow, window)
			if err != nil {
				logging.InfraEvent(
					r.Context(), slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String("plugin_id", pluginID),
					slog.String("tenant_id", tenantID),
					slog.String(logging.FieldFailureLocation, "ratelimit.plugin"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				)
				w.Header().Set("Retry-After", "5")
				platformhttp.RespondJSON(w, http.StatusServiceUnavailable, map[string]string{
					"error":     "plugin rate limit unavailable",
					"plugin_id": pluginID,
				})
				return
			}

			w.Header().Set("X-Plugin-RateLimit-Limit", strconv.Itoa(requestsPerWindow))
			w.Header().Set("X-Plugin-RateLimit-Remaining", strconv.Itoa(maxInt(0, requestsPerWindow-res.Current)))

			if !res.Allowed {
				w.Header().Set("Retry-After", strconv.Itoa(res.RetryAfter))
				platformhttp.RespondJSON(w, http.StatusTooManyRequests, map[string]string{
					"error":     "plugin rate limit exceeded",
					"plugin_id": pluginID,
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
