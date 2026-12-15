package http

import (
	"log/slog"
	"net/http"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// BreakGlassMiddleware parses X-Break-Glass headers into request context.
func BreakGlassMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active, reason := breakglass.RequestFromHTTP(r)
		if active {
			logging.LogSecurityEvent(
				r.Context(),
				slog.LevelWarn,
				"auth.break_glass.active",
				reason,
			)
			r = r.WithContext(breakglass.WithContext(r.Context(), true, reason))
		}
		next.ServeHTTP(w, r)
	})
}
