package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// TenantSecuritySource loads the rules a workspace sets for who may reach it
// (erpsecurity.Store).
type TenantSecuritySource interface {
	TenantAllowlistSource
	CheckSignIn(ctx context.Context, tenantID string, in erpsecurity.SignIn, now time.Time) (until time.Time, err error)
}

// SignInRulesMiddleware refuses a person whose sign-in to the host the
// workspace does not accept. It runs after TenantScopeMiddleware.
func SignInRulesMiddleware(source TenantSecuritySource) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scope := tenant.FromContext(r.Context())
			if scope.ImpersonatorID == "" {
				if _, err := checkSignIn(r.Context(), source, UserFromContext(r.Context()), scope.TenantID); err != nil {
					RespondError(w, r, err)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// checkSignIn applies the rules to people. An API key and a till have rules of
// their own, and a platform operator is not one of the workspace's people. Any
// other token says nothing about a sign-in, so it does not get past a rule.
func checkSignIn(ctx context.Context, source TenantSecuritySource, claims *platformauth.Claims, tenantID string) (time.Time, error) {
	if claims == nil || tenantID == "" || isAPIKeyUser(claims.UserID) || claims.DeviceID != "" || tenant.IsPlatformAdminRole(claims.Role) {
		return time.Time{}, nil
	}
	until, err := source.CheckSignIn(ctx, tenantID, erpsecurity.SignIn{UserID: claims.UserID, Method: claims.SignInMethod, At: claims.SignedInAt}, time.Now())
	if err != nil && apperr.IsForbidden(err) {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "tenant.sign_in_rules.denied", "sign_in_not_accepted",
			slog.String("tenant_id", tenantID),
			slog.String("user_id", claims.UserID),
			slog.String("method", claims.SignInMethod),
		)
	}
	return until, err
}

func isAPIKeyUser(userID string) bool { return strings.HasPrefix(userID, "apikey:") }

// AdmitSocket asks the workspace's allowlist and sign-in rules about a live
// connection, whose route is outside the middleware that asks them on every
// request. It answers when the sign-in behind it stops counting, or zero.
func AdmitSocket(ctx context.Context, source TenantSecuritySource, r *http.Request, claims *platformauth.Claims, tenantID string) (time.Time, error) {
	if source == nil || claims == nil || tenant.IsPlatformAdminRole(claims.Role) {
		return time.Time{}, nil
	}
	if err := checkAllowlist(ctx, source, r, claims, tenantID); err != nil {
		return time.Time{}, err
	}
	return checkSignIn(ctx, source, claims, tenantID)
}
