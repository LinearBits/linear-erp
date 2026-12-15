package ratelimit

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TenantRateLimitMiddleware is the API-wide limiter: one budget per tenant for
// all of its traffic. Its counter key is the tenant alone, so mount it once: a
// second use under the same chain shares that counter instead of having a
// budget of its own (a route that needs one uses a keyed limiter).
func TenantRateLimitMiddleware(rdb *redis.Client, requestsPerMinute int) func(http.Handler) http.Handler {
	inMemoryFallback := NewTenantRateLimiter(requestsPerMinute).Middleware
	if rdb == nil {
		return inMemoryFallback
	}

	tenantWindow := time.Minute
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			ctx := logging.WithOperation(r.Context(), "ratelimit", "tenant")
			if scope.TenantID == "" {
				// Apply a stricter fallback scope when tenant is unavailable.
				emptyTenantLimit := maxInt(1, requestsPerMinute/4)
				target := deriveEmptyTenantTarget(r, emptyTenantLimit)
				res, err := redisRateCheck(ctx, rdb, target.key, target.limit, tenantWindow)
				if err != nil {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
						logging.ErrorAttr(err),
						slog.String(logging.FieldFailureLocation, "ratelimit.tenant_empty"),
						slog.String(logging.FieldFailureStep, "redis_incr"),
						slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
						slog.Bool(logging.FieldRetryable, true),
					)
					if isAuthSensitivePath(r.URL.Path) {
						rejectAuthPathLimiterUnavailable(w, r, ctx, "tenant_empty_failclosed")
						return
					}
					inMemoryFallback(next).ServeHTTP(w, r)
					return
				}
				if !res.Allowed {
					rejectRateLimitedRequest(
						w,
						r,
						ctx,
						newRedisRateLimitDecision(target, res).withRejection("tenant rate limit exceeded", map[string]any{
							"retry_after_seconds": res.RetryAfter,
							"scope":               "tenant_empty",
						}),
					)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			// The per-tenant override (RATE_LIMIT_TENANT_<ID>_RPM) applies here as
			// in the in-memory limiter.
			target := deriveTenantTarget(scope.TenantID, TenantRateLimitConfig(scope.TenantID, requestsPerMinute))
			res, err := redisRateCheck(ctx, rdb, target.key, target.limit, tenantWindow)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit.tenant"),
					slog.String(logging.FieldFailureStep, "redis_incr"),
					slog.String("tenant_id", scope.TenantID),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
					slog.Bool(logging.FieldRetryable, true),
				)
				if isAuthSensitivePath(r.URL.Path) {
					rejectAuthPathLimiterUnavailable(w, r, ctx, "tenant_failclosed")
					return
				}
				inMemoryFallback(next).ServeHTTP(w, r)
				return
			}

			if !res.Allowed {
				rejectRateLimitedRequest(
					w,
					r,
					ctx,
					newRedisRateLimitDecision(target, res).withRejection("tenant rate limit exceeded", map[string]any{
						"retry_after_seconds": res.RetryAfter,
						"scope":               "tenant",
					}),
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// functionRateLimiter is an in-memory fallback for function rate limits when Redis fails.
var functionRateLimitFallback = newKeyedRateLimiter(60 * time.Second)

// FunctionRateLimitMiddleware applies per-function rate limiting for expensive
// operations like reports, AI assistants, and exports. When Redis fails, uses
// in-memory per-function+tenant fallback (no open-pass).
func FunctionRateLimitMiddleware(rdb *redis.Client, limits map[string]int) func(http.Handler) http.Handler {
	if len(limits) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	if rdb == nil {
		// Use in-memory fallback instead of disabling rate limiting entirely.
		// This prevents expensive functions (AI, reports) from being unprotected
		// when Redis is unavailable.
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				target, ok := resolveFunctionTarget(r, limits, "function_memory")
				if !ok {
					next.ServeHTTP(w, r)
					return
				}
				if !functionRateLimitFallback.allow(target.key, target.limit) {
					ctx := logging.WithOperation(r.Context(), "ratelimit", "function")
					rejectRateLimitedRequest(
						w,
						r,
						ctx,
						newFallbackRateLimitDecision(target, 60).withRejection(
							fmt.Sprintf("rate limit exceeded for %s", target.function),
							map[string]any{
								"function":            target.function,
								"retry_after_seconds": 60,
							}),
					)
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logging.WithOperation(r.Context(), "ratelimit", "function")
			target, ok := resolveFunctionTarget(r, limits, "function")
			if !ok {
				next.ServeHTTP(w, r)
				return
			}

			res, err := redisRateCheck(ctx, rdb, target.key, target.limit, time.Minute)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit.function"),
					slog.String(logging.FieldFailureStep, "redis_incr"),
					slog.String("function", target.function),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
					slog.Bool(logging.FieldRetryable, true),
				)
				if !functionRateLimitFallback.allow(target.key, target.limit) {
					rejectRateLimitedRequest(
						w,
						r,
						ctx,
						newFallbackRateLimitDecision(target, 60).withRejection(
							fmt.Sprintf("rate limit exceeded for %s", target.function),
							map[string]any{
								"function":            target.function,
								"retry_after_seconds": 60,
							}),
					)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			if !res.Allowed {
				rejectRateLimitedRequest(
					w,
					r,
					ctx,
					newRedisRateLimitDecision(target, res).withRejection(
						fmt.Sprintf("rate limit exceeded for %s", target.function),
						map[string]any{
							"function":            target.function,
							"retry_after_seconds": res.RetryAfter,
						},
					),
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

var (
	integrationFallbackMu sync.Mutex
	integrationFallbacks  = map[time.Duration]*keyedRateLimiter{}
)

// integrationRateLimitFallback is the in-memory limiter for one window, shared
// by every integration route that counts over it.
func integrationRateLimitFallback(window time.Duration) *keyedRateLimiter {
	integrationFallbackMu.Lock()
	defer integrationFallbackMu.Unlock()
	limiter, ok := integrationFallbacks[window]
	if !ok {
		limiter = newKeyedRateLimiter(window)
		integrationFallbacks[window] = limiter
	}
	return limiter
}

// CloseIntegrationFallbacks stops and clears all per-window integration
// fallback sweepers. Safe to call during graceful shutdown or test cleanup.
func CloseIntegrationFallbacks() {
	integrationFallbackMu.Lock()
	limiters := make([]*keyedRateLimiter, 0, len(integrationFallbacks))
	for window, limiter := range integrationFallbacks {
		limiters = append(limiters, limiter)
		delete(integrationFallbacks, window)
	}
	integrationFallbackMu.Unlock()
	for _, limiter := range limiters {
		limiter.Close()
	}
}

// IntegrationUserRateLimitMiddleware rate-limits integration endpoints per tenant+user+suffix.
// When Redis is available it uses a distributed counter; otherwise in-memory fallback (per instance).
func IntegrationUserRateLimitMiddleware(
	rdb *redis.Client,
	limit int,
	window time.Duration,
	suffix string,
) func(http.Handler) http.Handler {
	if limit <= 0 {
		limit = 30
	}
	if window <= 0 {
		window = time.Minute
	}
	fallback := integrationRateLimitFallback(window)
	fallbackRetry := max(1, int(window.Seconds()))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			claims := platformhttp.UserFromContext(r.Context())
			userID := ""
			if claims != nil {
				userID = claims.UserID
			}
			tenantID := scope.TenantID
			if tenantID == "" && claims != nil {
				tenantID = claims.TenantID
			}
			if userID == "" {
				userID = "anon"
			}
			if tenantID == "" {
				tenantID = "no-tenant"
			}
			key := fmt.Sprintf("rl:int:%s:%s:%s", suffix, tenantID, userID)

			ctx := logging.WithOperation(r.Context(), "ratelimit", "integration")

			if rdb != nil {
				res, err := redisRateCheck(ctx, rdb, key, limit, window)
				if err != nil {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
						logging.ErrorAttr(err),
						slog.String(logging.FieldFailureLocation, "ratelimit.integration"),
						slog.String(logging.FieldFailureStep, "redis_incr"),
						slog.String("integration_suffix", suffix),
						slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
						slog.Bool(logging.FieldRetryable, true),
					)
					if !fallback.allow(key, limit) {
						if shouldLogRateLimitReject("integration", key) {
							logging.InfraEvent(
								ctx, slog.LevelWarn, "http.ratelimit.rejected",
								slog.String("ratelimit_policy", "integration"),
								slog.String("rate_limit_key_fp", logging.EventID(key)),
								slog.String("integration_suffix", suffix),
								slog.String("tenant_id", tenantID),
								slog.Int("limit", limit),
							)
						}
						recordRateLimitRejection(r, tenantID, "integration")
						w.Header().Set("Retry-After", strconv.Itoa(fallbackRetry))
						platformhttp.RespondError(
							w,
							r,
							apperr.RateLimited("integration rate limit exceeded").WithDetails(map[string]any{
								"retry_after_seconds": fallbackRetry,
								"scope":               "integration_user",
							}),
						)
						return
					}
					next.ServeHTTP(w, r)
					return
				}
				if !res.Allowed {
					if shouldLogRateLimitReject("integration", key) {
						logging.InfraEvent(
							ctx, slog.LevelWarn, "http.ratelimit.rejected",
							slog.String("ratelimit_policy", "integration"),
							slog.String("rate_limit_key_fp", logging.EventID(key)),
							slog.String("integration_suffix", suffix),
							slog.String("tenant_id", tenantID),
							slog.Int("current", res.Current),
							slog.Int("limit", limit),
						)
					}
					recordRateLimitRejection(r, tenantID, "integration")
					w.Header().Set("Retry-After", strconv.Itoa(res.RetryAfter))
					platformhttp.RespondError(
						w,
						r,
						apperr.RateLimited("integration rate limit exceeded").WithDetails(map[string]any{
							"retry_after_seconds": res.RetryAfter,
							"scope":               "integration_user",
						}),
					)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			if !fallback.allow(key, limit) {
				if shouldLogRateLimitReject("integration", key) {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "http.ratelimit.rejected",
						slog.String("ratelimit_policy", "integration"),
						slog.String("rate_limit_key_fp", logging.EventID(key)),
						slog.String("integration_suffix", suffix),
						slog.String("tenant_id", tenantID),
						slog.Int("limit", limit),
					)
				}
				recordRateLimitRejection(r, tenantID, "integration")
				w.Header().Set("Retry-After", strconv.Itoa(fallbackRetry))
				platformhttp.RespondError(
					w,
					r,
					apperr.RateLimited("integration rate limit exceeded").WithDetails(map[string]any{
						"retry_after_seconds": fallbackRetry,
						"scope":               "integration_user",
					}),
				)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
