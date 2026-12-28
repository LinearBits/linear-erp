package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// authExemptPaths lists paths (relative to the /api/v1 subrouter) that do not
// require a JWT. Paths are matched case-insensitively after trimming a trailing
// slash. Use exact strings only — never HasSuffix/Contains which allow bypass.
var authExemptPaths = map[string]bool{
	"/functions/validateinvitationtoken":     true,
	"/functions/checktenanthostavailability": true,
	// /public-settings and /demo-request are served under /api/v1/public which
	// carries no auth middleware, so no entry is needed here.
	// /ws performs its own JWT validation via query-param token or Pad session.
	"/ws": true,
}

// standaloneAuthExemptPaths are password-reset, email-verification, customer
// sign-up and password-based invitation endpoints only exposed when ERP
// manages standalone credentials (sessionResolver == nil). Embedded in
// LinearBits, people sign up and accept invitations with their LinearBits
// account (/api/erp/invitations/accept-token), so nobody can create an ERP
// password account anonymously.
var standaloneAuthExemptPaths = map[string]bool{
	"/functions/acceptinvitation":        true,
	"/functions/publicregistercustomer":  true,
	"/functions/requestpasswordreset":    true,
	"/functions/resetpasswordwithtoken":  true,
	"/functions/verifyemail":             true,
	"/functions/resendverificationemail": true,
}

// SessionClaimsResolver resolves authenticated ERP claims directly from the host
// Pad session when running embedded inside Linear Pad (no bearer token needed).
// Returning (nil, nil) indicates no Pad session is present on the request.
type SessionClaimsResolver func(r *http.Request) (*platformauth.Claims, error)

func AuthMiddleware(jwtMgr pluginkit.TokenVerifier) func(http.Handler) http.Handler {
	return AuthMiddlewareWithSession(jwtMgr, nil)
}

func AuthMiddlewareWithSession(jwtMgr pluginkit.TokenVerifier, sessionResolver SessionClaimsResolver) func(http.Handler) http.Handler {
	return AuthMiddlewareWithOptions(jwtMgr, sessionResolver, sessionResolver != nil)
}

func AuthMiddlewareWithOptions(jwtMgr pluginkit.TokenVerifier, sessionResolver SessionClaimsResolver, disableStandaloneAuthPaths bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := logging.WithOperation(r.Context(), "auth", "jwt.validate")
			// Unconditional whitelist check for public/unauthenticated paths.
			// Exact map lookup prevents path-suffix bypass attacks.
			if isAuthExemptPathForMode(r.URL.Path, disableStandaloneAuthPaths) {
				next.ServeHTTP(w, r)
				return
			}

			// If claims are already set (e.g. by APIKeyMiddleware), skip JWT validation.
			if existing := r.Context().Value(platformauth.ClaimsContextKey); existing != nil {
				next.ServeHTTP(w, r)
				return
			}

			header := r.Header.Get("Authorization")
			if header == "" && sessionResolver != nil {
				claims, err := sessionResolver(r)
				if err != nil {
					RespondError(w, r, err)
					return
				}
				if claims != nil {
					ctx = withAuthenticatedClaimsContext(ctx, claims)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
			if header == "" {
				logLevel := slog.LevelWarn
				if isAnonymousAuthMeProbe(r.Method, r.URL.Path) {
					logLevel = slog.LevelDebug
				}
				logging.InfraEvent(
					ctx, logLevel, "auth.token.validation_failed",
					slog.String("failure_reason", "missing_header"),
					slog.String("error_kind", string(logging.ErrorKindClient)),
				)
				RespondError(
					w,
					r,
					apperr.UnauthorizedWithCode(apperr.ErrCodeTokenMissing, "missing authorization token"),
				)
				return
			}

			const prefix = "Bearer "
			if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.token.validation_failed",
					slog.String("failure_reason", "invalid_format"),
					slog.String("error_kind", string(logging.ErrorKindClient)),
				)
				RespondError(w, r, apperr.UnauthorizedWithCode(apperr.ErrCodeTokenInvalid, "invalid token format"))
				return
			}
			token := header[len(prefix):]
			if token == "" {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.token.validation_failed",
					slog.String("failure_reason", "empty_token"),
					slog.String("error_kind", string(logging.ErrorKindClient)),
				)
				RespondError(w, r, apperr.UnauthorizedWithCode(apperr.ErrCodeTokenInvalid, "invalid token format"))
				return
			}

			var claims *platformauth.Claims
			var err error
			claims, err = jwtMgr.ValidateToken(ctx, token)
			if err != nil {
				if errors.Is(err, platformauth.ErrAuthInfraFailure) {
					logging.InfraEvent(
						ctx, slog.LevelError, "auth.token.validation_failed",
						slog.String(logging.FieldFailureReason, "auth_infra_unavailable"),
						slog.String(logging.FieldFailureLocation, "http.AuthMiddleware"),
						slog.String(logging.FieldFailureStep, "validate_jwt"),
						logging.ErrorAttr(err),
						slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
					)
					RespondError(w, r, apperr.ServiceUnavailable("authentication service temporarily unavailable"))
					return
				}
				logging.InfraEvent(
					ctx, slog.LevelWarn, "auth.token.validation_failed",
					slog.String(logging.FieldFailureReason, "expired_or_invalid"),
					slog.String(logging.FieldFailureLocation, "http.AuthMiddleware"),
					slog.String(logging.FieldFailureStep, "validate_jwt"),
					logging.ErrorAttr(err),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				)
				RespondError(w, r, apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "invalid or expired token"))
				return
			}

			ctx = withAuthenticatedClaimsContext(ctx, claims)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// isAnonymousAuthMeProbe reports routine unauthenticated GET /auth/me session probes.
func isAnonymousAuthMeProbe(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	p := strings.TrimSuffix(strings.ToLower(path), "/")
	if p == "/auth/me" {
		return true
	}
	const apiPrefix = "/api/v1"
	if strings.HasPrefix(p, apiPrefix+"/") {
		relative := strings.TrimPrefix(p, apiPrefix)
		return relative == "/auth/me"
	}
	return false
}

func isAuthExemptPathForMode(path string, embedded bool) bool {
	p := strings.TrimSuffix(strings.ToLower(path), "/")
	if p == "" {
		p = "/"
	}
	if authExemptPaths[p] || (!embedded && standaloneAuthExemptPaths[p]) {
		return true
	}
	const apiPrefix = "/api/v1"
	if strings.HasPrefix(p, apiPrefix+"/") {
		relative := strings.TrimPrefix(p, apiPrefix)
		return authExemptPaths[relative] || (!embedded && standaloneAuthExemptPaths[relative])
	}
	return false
}

func UserFromContext(ctx context.Context) *platformauth.Claims {
	v := ctx.Value(platformauth.ClaimsContextKey)
	if v == nil {
		return nil
	}
	claims, ok := v.(*platformauth.Claims)
	if !ok {
		ictx := logging.RootContext("auth", "claims")
		logging.InfraEvent(
			ictx, slog.LevelWarn, "auth.claims.type_mismatch",
			slog.String("actual_type", fmt.Sprintf("%T", v)),
		)
		return nil
	}
	return claims
}

// WithClaimsForTest sets claims in the context for testing. Use when testing handlers
// that require UserFromContext without going through AuthMiddleware.
func WithClaimsForTest(ctx context.Context, claims *platformauth.Claims) context.Context {
	return withAuthenticatedClaimsContext(ctx, claims)
}
