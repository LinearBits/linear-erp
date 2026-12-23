package authhttp

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"log/slog"
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// HandleSessionLogout revokes the refresh cookie session without a valid access JWT.
// Used when the access token is expired or already cleared client-side.
func (h *AuthHandler) HandleSessionLogout(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "session_logout")
	refreshToken := h.extractRefreshToken(r)
	if refreshToken != "" {
		if err := h.sessions.LogoutWithRefreshToken(r.Context(), refreshToken); err != nil {
			platformhttp.RespondError(w, r, err)
			return
		}
	}
	h.clearRefreshCookieForRequest(w, r)
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"logout": true})
}

func (h *AuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "logout")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"logout": true})
		return
	}

	if err := h.sessions.Logout(r.Context(), claims.UserID, claims.SessionID, h.extractRefreshToken(r)); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") && h.jwtMgr != nil {
		tokenString := strings.TrimSpace(authz[len("Bearer "):])
		if tokenString != "" {
			if err := h.jwtMgr.RevokeToken(r.Context(), tokenString); err != nil {
				logging.InfraEvent(
					r.Context(), slog.LevelWarn, "auth.logout.revoke_access_failed",
					logging.ErrorAttr(err),
					slog.String("user_id", claims.UserID),
					slog.String(logging.FieldFailureLocation, "HandleLogout"),
					slog.String(logging.FieldFailureStep, "revoke_token"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
				)
			}
		}
	}
	platformauth.SignOutUserEverywhere(claims.UserID)
	logging.DomainEvent(
		r.Context(), "auth.session.closed",
		slog.String("user_id", claims.UserID),
	)
	h.clearRefreshCookieForRequest(w, r)
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"logout": true})
}

func (h *AuthHandler) HandleCreateHandoffCode(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "handoff_create")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		platformhttp.RespondError(w, r, apperr.Unauthorized("bearer token required"))
		return
	}
	accessToken := strings.TrimSpace(authz[len("Bearer "):])
	if accessToken == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("bearer token required"))
		return
	}
	code, err := h.handoff.Create(r.Context(), accessToken)
	if err != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelError, "auth.handoff.create_failed",
			logging.ErrorAttr(err),
			slog.String("user_id", claims.UserID),
			slog.String(logging.FieldFailureLocation, "HandleCreateHandoffCode"),
			slog.String(logging.FieldFailureStep, "create_code"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		platformhttp.RespondError(w, r, apperr.Internal("failed to create handoff code", err))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"handoff_code": code,
		"expires_in":   int(platformauth.HandoffCodeTTL().Seconds()),
	})
}

func (h *AuthHandler) HandleRedeemHandoffCode(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "handoff_redeem")
	if h.jwtMgr == nil {
		platformhttp.RespondError(w, r, apperr.Internal("token validation is not configured", nil))
		return
	}
	var req struct {
		HandoffCode string `json:"handoff_code"`
		// RefreshCookie false redeems the access token alone: a caller that
		// keeps it in memory and asks for a new handoff when it expires (the
		// ERP inside LinearBits Learn, on the LinearBits API origin) must not be
		// left holding an ERP refresh session there. Defaults to true.
		RefreshCookie *bool `json:"refresh_cookie,omitempty"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if strings.TrimSpace(req.HandoffCode) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("handoff_code is required"))
		return
	}
	accessToken, err := h.handoff.Redeem(r.Context(), strings.TrimSpace(req.HandoffCode))
	if err != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.handoff.redeem_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "HandleRedeemHandoffCode"),
			slog.String(logging.FieldFailureStep, "redeem_code"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		platformhttp.RespondError(w, r, apperr.Internal("failed to redeem handoff code", err))
		return
	}
	if accessToken == "" {
		platformhttp.RespondError(
			w,
			r,
			apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "handoff code not found or already used"),
		)
		return
	}
	claims, err := h.jwtMgr.ValidateToken(r.Context(), accessToken)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("invalid handoff token"))
		return
	}
	if checker := platformauth.GetUserStatusChecker(); checker != nil && claims.UserID != "" {
		active, statusErr := checker.IsUserActive(r.Context(), claims.UserID, claims.TenantID)
		if statusErr != nil {
			platformhttp.RespondError(w, r, apperr.ServiceUnavailable("authentication service temporarily unavailable"))
			return
		}
		if !active {
			platformhttp.RespondError(w, r, apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active"))
			return
		}
	}
	if isHandoffPlatformOperatorIdentity(claims) && !platformhttp.IsAdminLoginSurface(r) {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.handoff.platform_admin_surface_forbidden",
			slog.String(logging.FieldFailureLocation, "HandleRedeemHandoffCode"),
			slog.String(logging.FieldFailureStep, "host_isolation"),
			slog.String(logging.FieldFailureReason, "platform_admin_on_tenant_surface"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "platform_admin_surface_forbidden"),
		)
		platformhttp.RespondError(w, r, apperr.PlatformAdminWrongSurface(
			"platform admin accounts must sign in using the dedicated platform admin URL",
			platformhttp.PlatformAdminLoginRedirectURL(r),
		))
		return
	}
	// The admin host signs in platform operators only, as login does: a
	// workspace or setup account gets no session there.
	if platformhttp.IsAdminLoginSurface(r) && !isPlatformAdminRole(strings.TrimSpace(claims.Role)) {
		platformhttp.RespondError(w, r, apperr.Forbidden("Access denied. This panel is for platform administrators only."))
		return
	}
	if req.RefreshCookie != nil && !*req.RefreshCookie {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
			"access_token": accessToken,
		})
		return
	}
	// Host-only refresh cookies do not follow subdomain hops. Mint a refresh
	// session on the destination host so reload/restore works after handoff.
	refreshToken, expiresIn, issueErr := h.sessions.IssueRefreshSession(
		r.Context(),
		claims.UserID,
		claims.TenantID,
		claims.CompanyID,
		claims.SessionID,
	)
	if issueErr != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.handoff.refresh_issue_failed",
			logging.ErrorAttr(issueErr),
			slog.String("user_id", claims.UserID),
			slog.String(logging.FieldFailureLocation, "HandleRedeemHandoffCode"),
			slog.String(logging.FieldFailureStep, "issue_refresh_session"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		// Access token still works for this page load; do not fail redeem.
	} else if refreshToken != "" {
		h.setRefreshCookieForRequest(w, r, refreshToken, expiresIn)
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"access_token": accessToken,
	})
}

func isHandoffPlatformOperatorIdentity(claims *platformauth.Claims) bool {
	if claims == nil {
		return false
	}
	role := strings.TrimSpace(claims.Role)
	if isPlatformAdminRole(role) {
		return true
	}
	return strings.EqualFold(role, "setup_admin")
}
