package ratelimit

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var rateLimitRejectedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "rate_limit_rejected_total",
	Help: "Total rate-limited (rejected) requests by tenant, endpoint, and scope.",
}, []string{"tenant", "endpoint", "scope"})

var rateLimitRejectLogSampleEvery atomic.Int32

func init() {
	rateLimitRejectLogSampleEvery.Store(1)
}

// ConfigureRateLimitRejectLogSampling sets 429 structured log sampling (1 = log every rejection).
func ConfigureRateLimitRejectLogSampling(n int) {
	if n < 1 {
		n = 1
	}
	rateLimitRejectLogSampleEvery.Store(int32(n))
}

func shouldLogRateLimitReject(policy, key string) bool {
	return logging.ShouldSampleError(
		logging.EventID("http.ratelimit.reject", policy, key),
		int(rateLimitRejectLogSampleEvery.Load()),
	)
}

func recordRateLimitRejection(r *http.Request, tenantID, scope string) {
	endpoint := "unknown"
	if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
		endpoint = rc.RoutePattern()
	}
	if tenantID == "" {
		tenantID = "unknown"
	}
	rateLimitRejectedTotal.WithLabelValues(tenantID, endpoint, scope).Inc()
}

type rateLimitTarget struct {
	policy      string
	metricScope string
	key         string
	tenantID    string
	function    string
	limit       int
}

type rateLimitDecision struct {
	target              rateLimitTarget
	allowed             bool
	current             int
	retryAfter          int
	message             string
	details             map[string]any
	emitStandardHeaders bool
	remaining           int
	resetAt             int64
}

func newRedisRateLimitDecision(target rateLimitTarget, res redisRateCheckResult) rateLimitDecision {
	return rateLimitDecision{
		target:     target,
		allowed:    res.Allowed,
		current:    res.Current,
		retryAfter: res.RetryAfter,
	}
}

func newFallbackRateLimitDecision(target rateLimitTarget, retryAfter int) rateLimitDecision {
	return rateLimitDecision{
		target:     target,
		allowed:    false,
		current:    -1,
		retryAfter: retryAfter,
	}
}

func (d rateLimitDecision) withStandardHeaders(remaining int, resetAt int64) rateLimitDecision {
	d.emitStandardHeaders = true
	d.remaining = remaining
	d.resetAt = resetAt
	return d
}

func (d rateLimitDecision) withRejection(message string, details map[string]any) rateLimitDecision {
	d.message = message
	d.details = details
	return d
}

func emitRateLimitHeaders(w http.ResponseWriter, d rateLimitDecision) {
	if d.emitStandardHeaders {
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(d.target.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(d.remaining))
		if d.resetAt > 0 {
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(d.resetAt, 10))
		}
	}
	if d.retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(d.retryAfter))
	}
}

func rejectRateLimitedRequest(
	w http.ResponseWriter,
	r *http.Request,
	ctx context.Context,
	d rateLimitDecision,
) {
	emitRateLimitHeaders(w, d)
	if shouldLogRateLimitReject(d.target.policy, d.target.key) {
		attrs := []slog.Attr{
			slog.String("ratelimit_policy", d.target.policy),
			slog.String("rate_limit_key_fp", logging.EventID(d.target.key)),
			slog.Int("limit", d.target.limit),
		}
		if d.current >= 0 {
			attrs = append(attrs, slog.Int("current", d.current))
		}
		if d.target.tenantID != "" {
			attrs = append(attrs, slog.String("tenant_id", d.target.tenantID))
		}
		if d.target.function != "" {
			attrs = append(attrs, slog.String("function", d.target.function))
		}
		logging.InfraEvent(ctx, slog.LevelWarn, "http.ratelimit.rejected", attrs...)
	}
	recordRateLimitRejection(r, d.target.tenantID, d.target.metricScope)
	platformhttp.RespondError(w, r, apperr.RateLimited(d.message).WithDetails(d.details))
}

func rateLimitResetAt(retryAfter int) int64 {
	if retryAfter <= 0 {
		return 0
	}
	return time.Now().Add(time.Duration(retryAfter) * time.Second).Unix()
}

// statusSniffResponseWriter captures the status code for post-handle logging (e.g. httprate 429).
type statusSniffResponseWriter struct {
	http.ResponseWriter
	code        int
	wroteHeader bool
}

func (s *statusSniffResponseWriter) WriteHeader(code int) {
	if !s.wroteHeader {
		s.code = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusSniffResponseWriter) Write(b []byte) (int, error) {
	if !s.wroteHeader {
		s.code = http.StatusOK
		s.wroteHeader = true
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusSniffResponseWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the underlying writer so http.ResponseController can reach its
// Hijacker (WebSocket upgrades) and other optional interfaces.
func (s *statusSniffResponseWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// httprateKeyByTrustedProxyIP resolves the in-memory limiter bucket key using
// the same operator-configured trusted-proxy X-Forwarded-For hop count as the
// Redis-backed limiter (rateLimitKey), instead of httprate's default KeyByIP
// (which only trusts r.RemoteAddr and is spoofable behind any reverse proxy).
func httprateKeyByTrustedProxyIP(r *http.Request) (string, error) {
	return rateLimitKey(r), nil
}

// httprateLimitByIPWithLogging wraps chi/httprate in-memory IP limiting with structured
// logs and Prometheus counters on 429 (Too Many Requests).
func httprateLimitByIPWithLogging(
	policy string,
	requestsPerMinute int,
	window time.Duration,
) func(http.Handler) http.Handler {
	inner := httprate.LimitBy(requestsPerMinute, window, httprateKeyByTrustedProxyIP)
	return func(next http.Handler) http.Handler {
		h := inner(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logging.WithOperation(r.Context(), "ratelimit", policy)
			r = r.WithContext(ctx)
			sn := &statusSniffResponseWriter{ResponseWriter: w, code: http.StatusOK}
			h.ServeHTTP(sn, r)
			if sn.code != http.StatusTooManyRequests {
				return
			}
			key := rateLimitKey(r)
			tid := ""
			if scope := tenant.FromContext(r.Context()); scope.TenantID != "" {
				tid = scope.TenantID
			} else if claims := platformhttp.UserFromContext(r.Context()); claims != nil {
				tid = claims.TenantID
			}
			if shouldLogRateLimitReject(policy, key) {
				attrs := []slog.Attr{
					slog.String("ratelimit_policy", policy),
					slog.String("rate_limit_key_fp", logging.EventID(key)),
					slog.Int("limit", requestsPerMinute),
				}
				if tid != "" {
					attrs = append(attrs, slog.String("tenant_id", tid))
				}
				logging.InfraEvent(r.Context(), slog.LevelWarn, "http.ratelimit.rejected", attrs...)
			}
			recordRateLimitRejection(r, tid, policy)
		})
	}
}

// RateLimitMiddleware applies per-IP rate limiting. When a Redis client is
// provided it uses a distributed counter; otherwise it falls back to
// in-memory per-instance limiting.
func RateLimitMiddleware(requestsPerMinute int) func(http.Handler) http.Handler {
	return httprateLimitByIPWithLogging("global_ip_memory", requestsPerMinute, time.Minute)
}

// KeyRateLimit applies an in-memory limit whose bucket is keyFn(r).
// An empty key falls back to the trusted-proxy client IP.
func KeyRateLimit(policy string, requestsPerMinute int, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	inner := httprate.LimitBy(requestsPerMinute, time.Minute, func(r *http.Request) (string, error) {
		key := ""
		if keyFn != nil {
			key = keyFn(r)
		}
		if key == "" {
			key = rateLimitKey(r)
		}
		return policy + ":" + key, nil
	})
	return func(next http.Handler) http.Handler {
		h := inner(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sn := &statusSniffResponseWriter{ResponseWriter: w, code: http.StatusOK}
			h.ServeHTTP(sn, r)
			if sn.code == http.StatusTooManyRequests {
				recordRateLimitRejection(r, tenant.FromContext(r.Context()).TenantID, policy)
			}
		})
	}
}

// loginRateLimitUnavailable rejects credential attempts when staging or
// production has no Redis client. An in-memory fallback would be per process.
func loginRateLimitUnavailable(_ http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recordRateLimitRejection(r, "", "login_ip_failclosed")
		w.Header().Set("Retry-After", "5")
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("rate limiter temporarily unavailable").WithDetails(map[string]any{
			"retry_after_seconds": 5,
			"scope":               "login_ip_failclosed",
		}))
	})
}

// LoginRateLimitMiddleware applies the strict per-IP limit on login and other
// credential endpoints. With Redis the budget is shared by every replica and a
// Redis failure rejects the request (503) rather than loosening brute-force
// protection; without Redis (local development) it is per instance.
func LoginRateLimitMiddleware(rdb *redis.Client, requestsPerMinute int) func(http.Handler) http.Handler {
	if rdb == nil {
		if env, err := config.ParseEnv(os.Getenv("APP_ENV")); err == nil && env.IsProductionLike() {
			return loginRateLimitUnavailable
		}
		return httprateLimitByIPWithLogging("login_ip", requestsPerMinute, time.Minute)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logging.WithOperation(r.Context(), "ratelimit", "login_ip")
			target := rateLimitTarget{
				policy:      "login_ip",
				metricScope: "login_ip",
				key:         "rl:login:" + rateLimitKey(r),
				limit:       requestsPerMinute,
			}
			res, err := redisRateCheck(ctx, rdb, target.key, target.limit, time.Minute)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit.login_ip"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				)
				recordRateLimitRejection(r, "", "login_ip_failclosed")
				w.Header().Set("Retry-After", "5")
				platformhttp.RespondError(w, r, apperr.ServiceUnavailable("rate limiter temporarily unavailable").WithDetails(map[string]any{
					"retry_after_seconds": 5,
					"scope":               "login_ip_failclosed",
				}))
				return
			}
			decision := newRedisRateLimitDecision(target, res).
				withStandardHeaders(maxInt(0, target.limit-res.Current), rateLimitResetAt(res.RetryAfter)).
				withRejection("too many requests", map[string]any{"retry_after_seconds": res.RetryAfter})
			if !decision.allowed {
				rejectRateLimitedRequest(w, r, ctx, decision)
				return
			}
			emitRateLimitHeaders(w, decision)
			next.ServeHTTP(w, r)
		})
	}
}

// DistributedRateLimitMiddleware uses Redis for rate limiting that works across
// multiple backend instances. When Redis is nil it falls back to in-memory per-IP
// limiting at the full limit (single-instance operation). When a configured Redis
// backend fails at runtime it falls back to a STRICTER in-memory budget (see
// redisFailFallbackFraction) so a Redis outage cannot multiply the global limit by
// the instance count.
func DistributedRateLimitMiddleware(
	rdb *redis.Client,
	requestsPerMinute int,
	window time.Duration,
) func(http.Handler) http.Handler {
	if rdb == nil {
		return httprateLimitByIPWithLogging("global_ip_memory", requestsPerMinute, window)
	}

	// Tighter budget used only when a configured Redis fails at runtime.
	redisFailFallback := httprateLimitByIPWithLogging(
		"global_ip_memory_degraded", fallbackLimit(requestsPerMinute), window,
	)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logging.WithOperation(r.Context(), "ratelimit", "global_ip")
			target := deriveGlobalIPTarget(r, "global_ip", requestsPerMinute)

			res, err := redisRateCheck(ctx, rdb, target.key, target.limit, window)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit.global_ip"),
					slog.String(logging.FieldFailureStep, "redis_incr"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
					slog.Bool(logging.FieldRetryable, true),
				)
				// Auth/login paths fail toward stricter limits: when distributed
				// limiting is unavailable we fail CLOSED (503) on these endpoints so a
				// Redis outage can never loosen brute-force/credential-stuffing
				// protection across instances. Non-sensitive paths degrade to the
				// stricter per-instance budget instead of the full limit.
				if isAuthSensitivePath(r.URL.Path) {
					rejectAuthPathLimiterUnavailable(w, r, ctx, "global_ip_failclosed")
					return
				}
				redisFailFallback(next).ServeHTTP(w, r)
				return
			}

			decision := newRedisRateLimitDecision(target, res).
				withStandardHeaders(maxInt(0, target.limit-res.Current), rateLimitResetAt(res.RetryAfter)).
				withRejection("too many requests", map[string]any{
					"retry_after_seconds": res.RetryAfter,
				})
			if !decision.allowed {
				rejectRateLimitedRequest(w, r, ctx, decision)
				return
			}
			emitRateLimitHeaders(w, decision)

			next.ServeHTTP(w, r)
		})
	}
}

func rejectAuthPathLimiterUnavailable(w http.ResponseWriter, r *http.Request, _ context.Context, scope string) {
	if scope == "" {
		scope = "auth_path_failclosed"
	}
	recordRateLimitRejection(r, "", scope)
	w.Header().Set("Retry-After", "5")
	platformhttp.RespondError(w, r, apperr.ServiceUnavailable("rate limiter temporarily unavailable").WithDetails(map[string]any{
		"retry_after_seconds": 5,
		"scope":               scope,
	}))
}
