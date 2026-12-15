package http

import (
	"log/slog"
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// ActiveUserMiddleware rejects requests when the authenticated user's account
// is no longer active (DEF-009). Must run after AuthMiddleware / APIKeyMiddleware.
func ActiveUserMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checker := platformauth.GetUserStatusChecker()
			if checker == nil {
				next.ServeHTTP(w, r)
				return
			}
			claims := UserFromContext(r.Context())
			if claims == nil || claims.UserID == "" {
				next.ServeHTTP(w, r)
				return
			}
			// API keys use synthetic UserID=apikey:<id>; they are not rows in users.
			if strings.HasPrefix(claims.UserID, "apikey:") {
				next.ServeHTTP(w, r)
				return
			}
			active, err := checker.IsUserActive(r.Context(), claims.UserID, claims.TenantID)
			if err != nil {
				logging.InfraEvent(
					r.Context(), slog.LevelError, "auth.user_status.check_failed",
					logging.ErrorAttr(err),
					slog.String("user_id", claims.UserID),
				)
				RespondError(w, r, apperr.ServiceUnavailable("authentication service temporarily unavailable"))
				return
			}
			if !active {
				logging.LogSecurityEvent(
					r.Context(),
					slog.LevelWarn,
					"auth.user_status.inactive",
					"inactive_or_deleted",
					slog.String("user_id", claims.UserID),
				)
				RespondError(w, r, apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
