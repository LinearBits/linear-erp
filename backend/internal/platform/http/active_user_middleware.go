package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// CheckActiveUser verifies that userID in tenantID is still active via the
// registered UserStatusChecker. API keys (apikey:*) and nil checkers pass.
func CheckActiveUser(ctx context.Context, userID, tenantID, logEvent string) error {
	checker := platformauth.GetUserStatusChecker()
	if checker == nil || userID == "" || strings.HasPrefix(userID, "apikey:") {
		return nil
	}
	active, err := checker.IsUserActive(ctx, userID, tenantID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "auth.user_status.check_failed",
			logging.ErrorAttr(err),
			slog.String("user_id", userID),
		)
		return apperr.ServiceUnavailable("authentication service temporarily unavailable")
	}
	if !active {
		if logEvent == "" {
			logEvent = "auth.user_status.inactive"
		}
		logging.LogSecurityEvent(
			ctx,
			slog.LevelWarn,
			logEvent,
			"inactive_or_deleted",
			slog.String("user_id", userID),
		)
		return apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active")
	}
	return nil
}

// ActiveUserMiddleware rejects requests when the authenticated user's account
// is no longer active (DEF-009). Must run after AuthMiddleware / APIKeyMiddleware.
func ActiveUserMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := UserFromContext(r.Context())
			if claims == nil || claims.UserID == "" {
				next.ServeHTTP(w, r)
				return
			}
			if err := CheckActiveUser(r.Context(), claims.UserID, claims.TenantID, "auth.user_status.inactive"); err != nil {
				RespondError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
