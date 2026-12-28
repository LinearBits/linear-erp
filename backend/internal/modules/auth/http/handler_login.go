package authhttp

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	sessionsvc "github.com/LinearBits/linear-erp/internal/modules/auth/session"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "login")

	req, ok := h.validateLoginRequest(w, r)
	if !ok {
		return
	}

	// The X-Tenant-Hint header names the workspace when the body does not
	// (a subdomain-hosted login page sends it).
	// The hint is sanitized through the same normalization pipeline as
	// tenant_workspace to prevent injection or path traversal.
	if req.TenantWorkspace == "" {
		if hint := strings.TrimSpace(r.Header.Get("X-Tenant-Hint")); hint != "" {
			sanitized := sessionsvc.NormalizeTenantWorkspaceInput(hint)
			if sanitized != "" && !platformhttp.IsReservedTenantHost(sanitized) {
				logging.InfraEvent(r.Context(), slog.LevelDebug, "auth.login.hint_applied",
					slog.String(logging.FieldFailureLocation, "HandleLogin"),
					slog.String("sanitized_tenant_workspace", sanitized),
				)
				req.TenantWorkspace = sanitized
			}
		}
	}

	ctx := r.Context()
	scope := tenant.FromContext(ctx)

	if err := h.verifyLoginCaptcha(r, req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	res, err := h.sessions.Login(ctx, req.Email, req.Password, req.TenantWorkspace, scope.TenantID, authtypes.LoginOptions{
		Channel: func() string {
			channel := strings.TrimSpace(r.Header.Get("X-Login-Channel"))
			validChannels := map[string]bool{"web": true, "pos": true, "mobile": true}
			if channel == "" || !validChannels[channel] {
				return "web"
			}
			return channel
		}(),
		MFAToken: strings.TrimSpace(req.MFAToken),
		// The request surface class goes to the service so platform-admin
		// surface isolation is enforced in the service (not the transport layer).
		// The host-derived guard inside the service only fires on a tenant host;
		// this closes the apex/main-domain direct-API bypass for platform-admin
		// accounts that arrive on a non-admin surface.
		IsAdminSurface: platformhttp.IsAdminLoginSurface(r),
	})
	if err != nil {
		// The service rejects platform-admin logins on a non-admin surface with a
		// PlatformAdminWrongSurface error carrying an empty redirect (it is
		// request-bound). Fill in the redirect URL here before responding.
		err = h.fillPlatformAdminRedirect(r, err)
		h.handleLoginError(w, r, ctx, req.Email, err)
		return
	}

	h.respondWithLoginSuccess(w, r, ctx, req.Email, res, scope)
}

// captchaAfterFailures is how many recent failed logins for an email make the
// CAPTCHA mandatory for it; the platform-admin surface always requires it.
const captchaAfterFailures = 3

func (h *AuthHandler) verifyLoginCaptcha(r *http.Request, req *authtypes.LoginRequest) error {
	if !h.captcha.Enabled() {
		return nil
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !platformhttp.IsAdminLoginSurface(r) && h.sessions.LoginFailureCount(r.Context(), email) < captchaAfterFailures {
		return nil
	}
	return h.captcha.Verify(r.Context(), req.TurnstileToken, platformhttp.ClientIP(r))
}

func (h *AuthHandler) validateLoginRequest(w http.ResponseWriter, r *http.Request) (*authtypes.LoginRequest, bool) {
	var req authtypes.LoginRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.login.decode_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "decode_payload"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "decode_error"),
		)
		platformhttp.RespondError(w, r, err)
		return nil, false
	}

	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Password) == "" {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.login.validation_failed",
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "validate_required_fields"),
			slog.String(logging.FieldFailureReason, "missing_email_or_password"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "missing_credentials"),
		)
		platformhttp.RespondError(w, r, apperr.BadRequest("email and password are required"))
		return nil, false
	}

	return &req, true
}

// fillPlatformAdminRedirect rewrites a PlatformAdminWrongSurface error returned
// by the service (which carries an empty redirect URL because the URL is
// request-bound) so the response includes the dedicated platform-admin login URL
// derived from the current request. Non-matching errors pass through unchanged.
func (h *AuthHandler) fillPlatformAdminRedirect(r *http.Request, err error) error {
	var appErr *apperr.AppError
	if errors.As(err, &appErr) && appErr.ErrorCode == apperr.ErrCodePlatformAdminWrongSurface {
		return apperr.PlatformAdminWrongSurface(
			appErr.Message,
			platformhttp.PlatformAdminLoginRedirectURL(r),
		)
	}
	return err
}

func (h *AuthHandler) handleLoginError(
	w http.ResponseWriter,
	r *http.Request,
	ctx context.Context,
	email string,
	err error,
) {
	h.auditLoginFailure(ctx, email, err)

	var lockErr *platformauth.AccountLockedError
	if errors.As(err, &lockErr) {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.locked",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(email)))),
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "authenticate"),
			slog.String(logging.FieldFailureReason, "account_locked"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "account_locked"),
		)
		w.Header().Set("Retry-After", fmt.Sprintf("%.0f", lockErr.RetryAfter.Seconds()))
		// Retry-After is not readable cross-origin; the login page's
		// countdown reads the wait from the error details.
		platformhttp.RespondError(w, r, apperr.RateLimited("Account temporarily locked due to too many failed attempts").WithDetails(map[string]any{
			"retry_after_seconds": int(lockErr.RetryAfter.Seconds()),
		}))
		return
	}

	if apperr.HTTPStatus(err) == http.StatusInternalServerError {
		logging.InfraEvent(
			ctx, slog.LevelError, "auth.login.internal_error",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(email)))),
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "authenticate"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("auth_failure_reason", "internal_error"),
		)
	} else if errors.Is(err, authtypes.ErrUserSuspended) {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.suspended",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(email)))),
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "authenticate"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "user_suspended"),
		)
	} else {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.login.failed",
			logging.ErrorAttr(err),
			slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(email)))),
			slog.String(logging.FieldFailureLocation, "HandleLogin"),
			slog.String(logging.FieldFailureStep, "authenticate"),
			slog.String(logging.FieldFailureReason, "invalid_credentials_or_access_denied"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("auth_failure_reason", "invalid_credentials"),
		)
	}
	platformhttp.RespondError(w, r, err)
}

func (h *AuthHandler) respondWithLoginSuccess(
	w http.ResponseWriter,
	r *http.Request,
	ctx context.Context,
	email string,
	res *authtypes.LoginResult,
	scope tenant.Scope,
) {
	if h.auditWriter != nil {
		h.auditWriter.Write(scopeContextForLogin(ctx, res.User), "Auth", res.User.ID, "login_success", map[string]any{
			"email_hash":         logging.EventID(strings.ToLower(strings.TrimSpace(email))),
			"host":               r.Host,
			"resolved_tenant_id": res.User.TenantID,
		})
	}

	res.User.ImpersonatorID = scope.ImpersonatorID
	res.User.ImpersonatorRole = scope.ImpersonatorRole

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

func scopeContextForLogin(ctx context.Context, user *authtypes.User) context.Context {
	return auditscope.ContextForAudit(ctx, user)
}

func (h *AuthHandler) auditLoginFailure(ctx context.Context, email string, err error) {
	if h.auditWriter == nil {
		return
	}
	action := "login_failure"
	reason := "invalid_credentials"
	if errors.Is(err, authtypes.ErrUserSuspended) {
		reason = "account_suspended"
	} else if errors.Is(err, authtypes.ErrUserDeactivated) {
		reason = "account_deactivated"
	} else if errors.Is(err, authtypes.ErrMFARequired) {
		action = "login_mfa_required"
		reason = "mfa_required"
	} else if strings.Contains(strings.ToLower(err.Error()), "multi-factor") {
		action = "login_mfa_failed"
		reason = "invalid_mfa"
	} else {
		var lockErr *platformauth.AccountLockedError
		if errors.As(err, &lockErr) {
			reason = "account_locked"
		}
	}
	logging.L(ctx).LogAttrs(
		ctx, slog.LevelWarn, "login failure",
		slog.String(logging.FieldEvent, "http.auth.login_failure_audit"),
		slog.String(logging.FieldSeverity, logging.NormalizeSeverity(slog.LevelWarn)),
		slog.String("email_hash", logging.EventID(strings.ToLower(strings.TrimSpace(email)))),
		slog.String("reason", reason),
		logging.ErrorAttr(err),
	)
	h.auditWriter.Write(auditscope.ContextForAudit(ctx, nil), "Auth", email, action, map[string]any{"reason": reason})
}
