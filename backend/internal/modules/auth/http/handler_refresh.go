package authhttp

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Tenant surface cookie names (default).
const (
	refreshCookieName        = "lb_refresh_token"
	refreshPresentCookieName = "lb_refresh_present"
)

// Platform admin surface cookie names — separate namespace so both surfaces can
// hold independent refresh sessions in the same browser without contaminating each other.
const (
	platformRefreshCookieName        = "lb_pa_refresh_token"
	platformRefreshPresentCookieName = "lb_pa_refresh_present"
)

// Refresh cookie names exported for tests in the parent auth package.
const (
	RefreshCookieName                = refreshCookieName
	RefreshPresentCookieName         = refreshPresentCookieName
	PlatformRefreshCookieName        = platformRefreshCookieName
	PlatformRefreshPresentCookieName = platformRefreshPresentCookieName
)

// authSurfaceHeader is the request header the frontend uses to declare its surface.
const authSurfaceHeader = "X-Auth-Surface"

// refreshCookieNames returns the cookie names for the surface declared in the request.
func refreshCookieNames(r *http.Request) (tokenName, presentName string) {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get(authSurfaceHeader)), "platform") {
		return platformRefreshCookieName, platformRefreshPresentCookieName
	}
	return refreshCookieName, refreshPresentCookieName
}

func (h *AuthHandler) HandleRefreshToken(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "refresh_token")

	refreshToken := h.extractRefreshToken(r)
	if refreshToken == "" {
		h.clearRefreshCookieForRequest(w, r)
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.refresh.validation_failed",
			slog.String(logging.FieldFailureLocation, "HandleRefreshToken"),
			slog.String(logging.FieldFailureStep, "validate_refresh_token"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "missing_refresh_token"),
		)
		platformhttp.RespondError(w, r, apperr.BadRequest("refresh_token is required"))
		return
	}

	scope := tenant.FromContext(r.Context())
	res, err := h.sessions.RefreshWithToken(r.Context(), refreshToken, scope.TenantID)
	if err != nil {
		h.handleRefreshErrorForRequest(w, r, err)
		return
	}

	// A routine token refresh (every few minutes per open tab) is not an audit
	// event: it buried every real change in the audit log. Sign-ins, sign-outs
	// stay audited; refresh failures are logged.
	resp := authtypes.LoginResponse{
		AccessToken:      res.AccessToken,
		RefreshExpiresIn: int(res.RefreshExpiresIn.Seconds()),
		User:             res.User,
		TenantHost:       res.TenantHost,
		RedirectTo:       res.RedirectTo,
		Surface:          res.Surface,
	}
	h.deliverRefreshToken(w, r, &resp, res.RefreshToken, res.RefreshExpiresIn)
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// deliverRefreshToken hands a new refresh token to the caller. Browsers get it
// only as the HttpOnly cookie and never in the body (SEC-018). The native app
// (platformhttp.IsNativeClientRequest) has no cookie jar it can trust across
// launches; it gets the token in the body to keep in the device keychain and
// no cookie, so its requests never carry an ambient credential.
func (h *AuthHandler) deliverRefreshToken(w http.ResponseWriter, r *http.Request, resp *authtypes.LoginResponse, token string, maxAge time.Duration) {
	if token == "" {
		return
	}
	if platformhttp.IsNativeClientRequest(r) {
		resp.RefreshToken = token
		return
	}
	h.setRefreshCookieForRequest(w, r, token, maxAge)
}

func (h *AuthHandler) extractRefreshToken(r *http.Request) string {
	tokenName, _ := refreshCookieNames(r)
	refreshToken := ""
	if r.ContentLength > 0 && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		var req struct {
			RefreshToken string `json:"refresh_token"`
		}
		if err := platformhttp.DecodeJSON(r, &req); err == nil {
			refreshToken = strings.TrimSpace(req.RefreshToken)
		}
	}
	if refreshToken == "" {
		if cookie, err := r.Cookie(tokenName); err == nil {
			refreshToken = strings.TrimSpace(cookie.Value)
		}
	}
	return refreshToken
}

func (h *AuthHandler) handleRefreshErrorForRequest(w http.ResponseWriter, r *http.Request, err error) {
	origErr := err
	if isTerminalRefreshFailure(err) {
		h.clearRefreshCookieForRequest(w, r)
	}
	if isRefreshAuthenticationError(err) {
		err = apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "invalid or expired token")
	}
	logging.InfraEvent(
		r.Context(), slog.LevelWarn, "auth.refresh.failed",
		logging.ErrorAttr(origErr),
		slog.String(logging.FieldFailureLocation, "HandleRefreshToken"),
		slog.String(logging.FieldFailureStep, "refresh_with_token"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		slog.String("auth_failure_reason", "invalid_or_expired_refresh"),
	)
	platformhttp.RespondError(w, r, err)
}

func isTerminalRefreshFailure(err error) bool {
	// Another workspace's address: the session stays valid on its own one.
	if errors.Is(err, authtypes.ErrWrongWorkspace) {
		return false
	}
	if isRefreshAuthenticationError(err) {
		return true
	}
	for current := err; current != nil; current = errors.Unwrap(current) {
		var appErr *apperr.AppError
		ok := errors.As(current, &appErr)
		if ok && (appErr.Status == http.StatusBadRequest || appErr.Status == http.StatusUnauthorized || appErr.Status == http.StatusForbidden) {
			return true
		}
	}
	return false
}

func isRefreshAuthenticationError(err error) bool {
	if errors.Is(err, platformauth.ErrInvalidToken) {
		return true
	}
	for current := err; current != nil; current = errors.Unwrap(current) {
		var appErr *apperr.AppError
		ok := errors.As(current, &appErr)
		if ok && appErr.Status == http.StatusUnauthorized && appErr.ErrorCode == apperr.ErrCodeTokenExpired {
			return true
		}
	}
	return false
}

func (h *AuthHandler) refreshCookieOptions() (secure bool, sameSite http.SameSite) {
	secure = h.appEnv.IsProductionLike()
	sameSite = http.SameSiteStrictMode
	if !secure {
		sameSite = http.SameSiteLaxMode
	}
	return secure, sameSite
}

// setRefreshCookieForRequest issues HttpOnly refresh cookie using the surface
// declared by the caller via X-Auth-Surface.
func (h *AuthHandler) setRefreshCookieForRequest(w http.ResponseWriter, r *http.Request, token string, maxAge time.Duration) {
	tokenName, presentName := refreshCookieNames(r)
	secure, sameSite := h.refreshCookieOptions()
	//nolint:gosec // G124: Secure/SameSite are configured dynamically by refreshCookieOptions.
	http.SetCookie(w, &http.Cookie{
		Name:     tokenName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
	//nolint:gosec // G124: intentional non-HttpOnly session presence indicator; no secret value.
	http.SetCookie(w, &http.Cookie{
		Name:     presentName,
		Value:    "1",
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: false,
		Secure:   secure,
		SameSite: sameSite,
	})
}

// clearRefreshCookieForRequest clears the surface-specific refresh cookies.
func (h *AuthHandler) clearRefreshCookieForRequest(w http.ResponseWriter, r *http.Request) {
	tokenName, presentName := refreshCookieNames(r)
	secure, sameSite := h.refreshCookieOptions()
	//nolint:gosec // G124: Secure/SameSite are configured dynamically by refreshCookieOptions.
	http.SetCookie(w, &http.Cookie{
		Name:     tokenName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
	//nolint:gosec // G124: intentional non-HttpOnly session presence indicator; no secret value.
	http.SetCookie(w, &http.Cookie{
		Name:     presentName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   secure,
		SameSite: sameSite,
	})
}
