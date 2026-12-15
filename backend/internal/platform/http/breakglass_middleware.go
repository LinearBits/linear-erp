package http

import (
	"log/slog"
	"net/http"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// BreakGlassMiddleware parses X-Break-Glass headers into request context. An
// override must say why (X-Break-Glass-Reason): a request asking for one
// without a reason is refused rather than served as an ordinary request.
func BreakGlassMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active, reason := breakglass.RequestFromHTTP(r)
		if active {
			if reason == "" {
				RespondError(w, r, apperr.BadRequest(breakglass.HeaderBreakGlassReason+" is required with "+breakglass.HeaderBreakGlass))
				return
			}
			if utf8.RuneCountInString(reason) > breakglass.MaxReasonLength {
				RespondError(w, r, apperr.BadRequest(breakglass.HeaderBreakGlassReason+" is too long"))
				return
			}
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
