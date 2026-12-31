package authhttp

import (
	"container/list"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/session"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (h *AuthHandler) WithOIDCClient(client *oidcclient.Client) *AuthHandler {
	h.oidcClient = client
	return h
}

func (h *AuthHandler) WithOIDCStateStore(store oidcclient.StateStore) *AuthHandler {
	h.oidcStateStore = store
	if h.oidcClient != nil {
		h.oidcClient.WithStateStore(store)
	}
	return h
}

func (h *AuthHandler) WithTenantOIDCLoader(loader TenantOIDCLoader) *AuthHandler {
	h.tenantOIDC = loader
	return h
}

func (h *AuthHandler) WithTenantSSOConfigUpdater(updater TenantSSOConfigUpdater) *AuthHandler {
	h.tenantSSOConfig = updater
	return h
}

func (h *AuthHandler) resolveOIDCClient(ctx context.Context, tenantWorkspace string) *oidcclient.Client {
	workspace := strings.TrimSpace(tenantWorkspace)
	if h.tenantOIDC != nil && workspace != "" {
		cfg, err := h.tenantOIDC.LoadTenantOIDCForHost(ctx, workspace)
		if err != nil {
			// Tenant workspace was specified but SSO config is missing or invalid — do not
			// fall back to platform OIDC (would send users to the wrong IdP).
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.oidc.tenant_config_load_failed",
				slog.String("workspace", workspace),
				logging.ErrorAttr(err),
			)
			return nil
		}
		if cfg != nil {
			client := h.tenantOIDCClient(oidcclient.Config{
				Issuer:             cfg.Issuer,
				ClientID:           cfg.ClientID,
				ClientSecret:       cfg.ClientSecret,
				ProviderLabel:      cfg.ProviderLabel,
				TrustProviderEmail: cfg.TrustProviderEmail,
			})
			if client.Enabled() {
				return client
			}
		}
	}
	if h.oidcClient != nil && h.oidcClient.Enabled() {
		return h.oidcClient
	}
	return nil
}

const maxTenantOIDCClients = 256

func (h *AuthHandler) tenantOIDCCacheCap() int {
	if h.tenantOIDCCap > 0 {
		return h.tenantOIDCCap
	}
	return maxTenantOIDCClients
}

// tenantOIDCClient returns the client for a tenant's OIDC setting from a
// bounded LRU cache, creating it on first use; a changed setting gets a client
// of its own while evicting the least-recently-used entry at capacity.
func (h *AuthHandler) tenantOIDCClient(cfg oidcclient.Config) *oidcclient.Client {
	h.tenantOIDCMu.Lock()
	defer h.tenantOIDCMu.Unlock()
	if elem, ok := h.tenantOIDCClients[cfg]; ok {
		h.tenantOIDCOrder.MoveToBack(elem)
		return elem.Value.(tenantOIDCCacheEntry).client
	}
	if h.tenantOIDCClients == nil {
		h.tenantOIDCClients = make(map[oidcclient.Config]*list.Element)
	}
	capLimit := h.tenantOIDCCacheCap()
	for len(h.tenantOIDCClients) >= capLimit {
		oldest := h.tenantOIDCOrder.Front()
		if oldest == nil {
			break
		}
		evicted := oldest.Value.(tenantOIDCCacheEntry)
		h.tenantOIDCOrder.Remove(oldest)
		delete(h.tenantOIDCClients, evicted.cfg)
	}
	client := oidcclient.NewClient(cfg).WithStateStore(h.oidcStateStore)
	elem := h.tenantOIDCOrder.PushBack(tenantOIDCCacheEntry{cfg: cfg, client: client})
	h.tenantOIDCClients[cfg] = elem
	return client
}

func (h *AuthHandler) tenantDomainAllowlist(ctx context.Context, tenantWorkspace string) ([]string, error) {
	if h.tenantOIDC == nil || strings.TrimSpace(tenantWorkspace) == "" {
		return nil, nil
	}
	cfg, err := h.tenantOIDC.LoadTenantOIDCForHost(ctx, tenantWorkspace)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.oidc.domain_allowlist_load_failed",
			slog.String("workspace", tenantWorkspace),
			logging.ErrorAttr(err),
		)
		return nil, err
	}
	if cfg == nil {
		return nil, nil
	}
	return cfg.DomainAllowlist, nil
}

// HandleOIDCConfig returns authorization URL metadata for the SPA login flow.
func (h *AuthHandler) HandleOIDCConfig(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "oidc_config")

	tenantWorkspace := strings.TrimSpace(r.URL.Query().Get("tenant_workspace"))
	client := h.resolveOIDCClient(r.Context(), tenantWorkspace)
	if client == nil {
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}

	redirectURI := strings.TrimSpace(r.URL.Query().Get("redirect_uri"))
	if redirectURI == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("redirect_uri is required"))
		return
	}

	// Defense-in-depth: validate redirect_uri's origin against the CORS allowlist
	// so an open-redirect cannot send the authorization code to an attacker-controlled
	// endpoint. corsOrigins is wired from Config.CORSOrigins in auth module.go
	// buildHandler. An empty allowlist fails closed.
	if err := validateRedirectURIOrigin(redirectURI, h.corsOrigins); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("redirect_uri origin is not allowed"))
		return
	}

	authURL, state, err := client.BeginLogin(r.Context(), redirectURI, tenantWorkspace)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("failed to start oidc login", err))
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"enabled":           true,
		"authorization_url": authURL,
		"state":             state,
		"provider_label":    client.Label(),
	})
}

// HandleOIDCCallback exchanges an authorization code for ERP session tokens.
func (h *AuthHandler) HandleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "oidc_callback")

	var req struct {
		Code            string `json:"code"`
		State           string `json:"state"`
		TenantWorkspace string `json:"tenant_workspace"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	if strings.TrimSpace(req.Code) == "" || strings.TrimSpace(req.State) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("code and state are required"))
		return
	}

	tenantWorkspace := strings.TrimSpace(req.TenantWorkspace)
	client := h.resolveOIDCClient(r.Context(), tenantWorkspace)
	if client == nil {
		platformhttp.RespondJSON(w, http.StatusNotImplemented, map[string]any{
			"code":    "not_implemented",
			"message": "OIDC is not configured for this workspace.",
			"enabled": false,
		})
		return
	}

	exchange, err := client.ExchangeForWorkspace(r.Context(), req.State, req.Code, tenantWorkspace)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("oidc authentication failed"))
		return
	}
	if strings.TrimSpace(exchange.TenantWorkspace) != tenantWorkspace {
		platformhttp.RespondError(w, r, apperr.Unauthorized("oidc authentication failed"))
		return
	}

	allowlist, allowlistErr := h.tenantDomainAllowlist(r.Context(), tenantWorkspace)
	if allowlistErr != nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("unable to verify workspace domain policy"))
		return
	}
	if len(allowlist) > 0 {
		if !emailDomainAllowed(exchange.Email, allowlist) {
			platformhttp.RespondError(w, r, apperr.Forbidden("email domain not allowed for this workspace"))
			return
		}
	}

	ctx := r.Context()
	scope := tenant.FromContext(ctx)
	res, err := h.sessions.LoginWithOIDCIdentity(
		ctx,
		session.OIDCIdentity{Issuer: exchange.Issuer, Subject: exchange.Subject, Email: exchange.Email},
		tenantWorkspace,
		scope.TenantID,
		authtypes.LoginOptions{
			Channel:           "web",
			IsAdminSurface:    platformhttp.IsAdminLoginSurface(r),
			OIDCEmailVerified: exchange.EmailVerified,
		},
	)
	if err != nil {
		err = h.fillPlatformAdminRedirect(r, err)
		h.auditLoginFailure(ctx, exchange.Email, err)
		platformhttp.RespondError(w, r, err)
		return
	}

	h.respondWithLoginSuccess(w, r, ctx, exchange.Email, res, scope)
}

func oidcPublicFeatures(client *oidcclient.Client) map[string]any {
	enabled := client != nil && client.Enabled()
	return map[string]any{
		"registration_enabled": true,
		"social_login":         enabled,
		"oidc_enabled":         enabled,
		"oidc_provider_label":  "",
	}
}

func enrichOIDCPublicSettings(features map[string]any, client *oidcclient.Client) {
	if client == nil || !client.Enabled() {
		return
	}
	features["social_login"] = true
	features["oidc_enabled"] = true
	features["oidc_provider_label"] = client.Label()
}

// validateRedirectURIOrigin returns an error when the redirect URI's origin
// (scheme + host) is not present in the provided CORS allowlist.
// It accepts exact matches, wildcard suffixes (https://*.example.com), and
// loopback dev aliases (localhost / 127.0.0.1 on the same port).
func validateRedirectURIOrigin(redirectURI string, allowed []string) error {
	if len(allowed) == 0 {
		return fmt.Errorf("redirect_uri origin allowlist is empty")
	}
	u, err := url.Parse(redirectURI)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return fmt.Errorf("redirect_uri is not a valid absolute URL")
	}

	// Build the bare origin: scheme + "://" + host (no trailing slash, no path).
	origin := u.Scheme + "://" + u.Host

	if platformhttp.IsAllowedCORSOrigin(origin, allowed) {
		return nil
	}

	return fmt.Errorf("redirect_uri origin %q is not in the CORS allowlist", origin)
}

func emailDomainAllowed(email string, allowlist []string) bool {
	if len(allowlist) == 0 {
		return true
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(email)), "@")
	if len(parts) != 2 || parts[1] == "" {
		return false
	}
	domain := parts[1]
	for _, d := range allowlist {
		if strings.ToLower(strings.TrimSpace(d)) == domain {
			return true
		}
	}
	return false
}
