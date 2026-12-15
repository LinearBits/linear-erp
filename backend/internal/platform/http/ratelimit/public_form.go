package ratelimit

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/httprate"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// PublicFormRateLimitMiddleware limits an unauthenticated form endpoint (a
// contact or demo-request form) to limit submissions per window per client IP.
// The bucket is the form's own (policy), so a flood of submissions cannot use
// up the sign-in budget of everyone behind the same address. With Redis the
// budget is shared by every replica; without it, or while Redis fails, it is
// per instance.
func PublicFormRateLimitMiddleware(rdb *redis.Client, policy string, limit int, window time.Duration) func(http.Handler) http.Handler {
	memory := httprate.LimitBy(limit, window, func(r *http.Request) (string, error) {
		return policy + ":" + rateLimitKey(r), nil
	})
	return func(next http.Handler) http.Handler {
		inMemory := memory(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb == nil {
				serveCountingRejections(inMemory, w, r, policy)
				return
			}
			ctx := logging.WithOperation(r.Context(), "ratelimit", policy)
			target := rateLimitTarget{
				policy:      policy,
				metricScope: policy,
				key:         "rl:" + policy + ":" + rateLimitKey(r),
				limit:       limit,
			}
			res, err := redisRateCheck(ctx, rdb, target.key, target.limit, window)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ratelimit.redis.check_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "ratelimit."+policy),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				)
				serveCountingRejections(inMemory, w, r, policy)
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

func serveCountingRejections(h http.Handler, w http.ResponseWriter, r *http.Request, policy string) {
	sn := &statusSniffResponseWriter{ResponseWriter: w, code: http.StatusOK}
	h.ServeHTTP(sn, r)
	if sn.code == http.StatusTooManyRequests {
		recordRateLimitRejection(r, "", policy)
	}
}
