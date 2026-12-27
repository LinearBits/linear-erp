package authhttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/mfa"
	"github.com/LinearBits/linear-erp/internal/modules/auth/session"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// OIDCMFACompleter finishes an SSO sign-in the callback held for MFA.
type OIDCMFACompleter interface {
	CompleteOIDCMFA(
		ctx context.Context,
		challenge, code, tenantWorkspace, expectedTenantID string,
		opts authtypes.LoginOptions,
	) (*authtypes.LoginResult, error)
}

// HandleOIDCMFA finishes an SSO sign-in that /auth/oidc/callback answered
// with reason "mfa_required": it takes that answer's mfa_challenge and an
// authenticator (or recovery) code.
func (h *AuthHandler) HandleOIDCMFA(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "oidc_mfa")
	completer, ok := h.sessions.(OIDCMFACompleter)
	if !ok {
		platformhttp.RespondError(w, r, apperr.NotImplemented("SSO multi-factor sign-in is not available"))
		return
	}
	var req struct {
		MFAChallenge    string `json:"mfa_challenge"`
		Code            string `json:"code"`
		TenantWorkspace string `json:"tenant_workspace"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	if strings.TrimSpace(req.MFAChallenge) == "" || len(req.MFAChallenge) > 4096 {
		platformhttp.RespondError(w, r, apperr.BadRequest("mfa_challenge is required"))
		return
	}
	if !mfa.IsRecoveryCode(req.Code) {
		if err := validation.OTPCode("code", req.Code, 6); err != nil {
			platformhttp.RespondError(w, r, apperr.BadRequest(apperr.ClientMessage(err)))
			return
		}
	}
	ctx := r.Context()
	scope := tenant.FromContext(ctx)
	res, err := completer.CompleteOIDCMFA(ctx, req.MFAChallenge, req.Code, strings.TrimSpace(req.TenantWorkspace), scope.TenantID,
		authtypes.LoginOptions{Channel: "web", IsAdminSurface: platformhttp.IsAdminLoginSurface(r)})
	if err != nil {
		platformhttp.RespondError(w, r, h.fillPlatformAdminRedirect(r, err))
		return
	}
	h.respondWithLoginSuccess(w, r, ctx, res.User.Email, res, scope)
}

var _ OIDCMFACompleter = (*session.Service)(nil)
