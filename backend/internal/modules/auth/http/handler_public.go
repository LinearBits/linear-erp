package authhttp

import (
	"net/http"

	sessionsvc "github.com/LinearBits/linear-erp/internal/modules/auth/session"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (h *AuthHandler) HandlePublicSettings(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "public_settings")

	appName := h.appName
	if appName == "" {
		appName = "ERP Escape"
	}

	// The login page of a workspace offers that workspace's own IdP: a tenant
	// with SSO configured must get the button (and its provider's label) even
	// when the platform has no IdP of its own.
	workspace := sessionsvc.NormalizeTenantWorkspaceInput(r.Header.Get("X-Tenant-Hint"))
	if platformhttp.IsReservedTenantHost(workspace) {
		workspace = ""
	}
	oidcClient := h.resolveOIDCClient(r.Context(), workspace)

	authMethod := "email_password"
	if oidcClient != nil {
		authMethod = "email_password,oidc"
	}

	features := oidcPublicFeatures(oidcClient)
	enrichOIDCPublicSettings(features, oidcClient)
	if h.captcha.Enabled() {
		features["turnstile_site_key"] = h.captcha.SiteKey()
		features["captcha_required"] = platformhttp.IsAdminLoginSurface(r)
		if a, ok := h.captcha.(interface{ Action() string }); ok && a.Action() != "" {
			features["turnstile_action"] = a.Action()
		}
	}

	body := map[string]any{
		"app_name":    appName,
		"auth_method": authMethod,
		"features":    features,
	}
	// A workspace address greets people with the workspace's own name.
	if workspace != "" && h.sessions != nil {
		if name := h.sessions.WorkspaceDisplayName(r.Context(), workspace); name != "" {
			body["workspace_name"] = name
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, body)
}
