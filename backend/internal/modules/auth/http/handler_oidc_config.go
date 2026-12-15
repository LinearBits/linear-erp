package authhttp

import (
	"net/http"
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenantsettings"
)

// TenantOIDCProviderConfigRequest is the request body for per-tenant OIDC
// provider configuration management.
type TenantOIDCProviderConfigRequest struct {
	Issuer          string   `json:"issuer"`
	ClientID        string   `json:"client_id"`
	ClientSecret    string   `json:"client_secret"`
	ProviderLabel   string   `json:"provider_label"`
	DomainAllowlist []string `json:"domain_allowlist"`
	// TrustProviderEmail is optional; omitting it keeps the saved setting.
	TrustProviderEmail *bool `json:"trust_provider_email"`
}

// HandleUpsertTenantOIDCConfig handles POST /auth/admin/oidc/config to set or
// update the per-tenant OIDC provider configuration.
func (h *AuthHandler) HandleUpsertTenantOIDCConfig(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "upsert_tenant_oidc_config")
	if err := platformauth.CheckPermission(r.Context(), "users", platformauth.ActionAdmin); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	var req TenantOIDCProviderConfigRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Issuer) == "" || strings.TrimSpace(req.ClientID) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("issuer and client_id are required"))
		return
	}

	scope := tenant.FromContext(r.Context())
	tenantID := strings.TrimSpace(scope.TenantID)
	if tenantID == "" {
		platformhttp.RespondError(w, r, apperr.Forbidden("tenant context required"))
		return
	}

	if h.tenantSSOConfig == nil {
		platformhttp.RespondError(w, r, apperr.Internal("oidc config persistence unavailable", nil))
		return
	}

	enabled := true
	issuer := strings.TrimSpace(req.Issuer)
	clientID := strings.TrimSpace(req.ClientID)
	label := strings.TrimSpace(req.ProviderLabel)
	secret := strings.TrimSpace(req.ClientSecret)
	allowlist := req.DomainAllowlist
	if allowlist == nil {
		allowlist = []string{}
	}

	saved, err := h.tenantSSOConfig.UpdateTenantSsoConfig(r.Context(), tenantsettings.UpdateTenantSsoConfigRequest{
		Enabled:            &enabled,
		Issuer:             &issuer,
		ClientID:           &clientID,
		ProviderLabel:      &label,
		ClientSecret:       &secret,
		DomainAllowlist:    allowlist,
		TrustProviderEmail: req.TrustProviderEmail,
	})
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"status":               "saved",
		"tenant_id":            tenantID,
		"issuer":               saved.Issuer,
		"client_id":            saved.ClientID,
		"provider_label":       saved.ProviderLabel,
		"enabled":              saved.Enabled,
		"trust_provider_email": saved.TrustProviderEmail,
	})
}
