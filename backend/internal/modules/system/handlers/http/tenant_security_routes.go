package systemhttp

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/ipallowlist"
)

// TenantSecurityRoutes serves ERP-wide tenant IP allowlist settings.
type TenantSecurityRoutes struct {
	store *erpsecurity.Store
	authz plugincaps.AuthorizationPort
}

// NewTenantSecurityRoutes returns the tenant security routes gated by authz.
func NewTenantSecurityRoutes(store *erpsecurity.Store, authz plugincaps.AuthorizationPort) *TenantSecurityRoutes {
	return &TenantSecurityRoutes{store: store, authz: authz}
}

func (h *TenantSecurityRoutes) Mount(r chi.Router) {
	r.Get("/tenants/{tenantId}/security/ip-allowlist", h.handleGet)
	r.Put("/tenants/{tenantId}/security/ip-allowlist", h.handlePut)
}

func (h *TenantSecurityRoutes) handleGet(w http.ResponseWriter, r *http.Request) {
	tenantID, err := h.authorizeTenant(r, plugincaps.ActionView)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	settings, err := h.store.Get(r.Context(), tenantID)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Wrap("load tenant security", err))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

func (h *TenantSecurityRoutes) handlePut(w http.ResponseWriter, r *http.Request) {
	tenantID, err := h.authorizeTenant(r, plugincaps.ActionEdit)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var body erpsecurity.Settings
	if err := platformhttp.DecodeJSONStrict(r, &body); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	body.TenantID = tenantID
	cidrs, err := allowlistCIDRs(body.AllowedCIDRs)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	body.AllowedCIDRs = ipallowlist.NormalizeCIDRs(cidrs)
	// Saving must not lock out the admin making the change.
	if clientIP := platformhttp.ClientIP(r); !body.AllowsClientIP(clientIP, "web") {
		platformhttp.RespondError(w, r, apperr.Validation(
			"the allowlist must include your current address ("+clientIP+") while web enforcement is on"))
		return
	}
	if err := h.store.Upsert(r.Context(), body); err != nil {
		platformhttp.RespondError(w, r, apperr.Wrap("save tenant security", err))
		return
	}
	// Live connections close and open again under the new list.
	platformhttp.InvalidateTenantCache(tenantID)
	settings, err := h.store.Get(r.Context(), tenantID)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Wrap("reload tenant security", err))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, settings)
}

// authorizeTenant allows a tenant user with settings permission to manage
// their own tenant's allowlist, and a platform operator any tenant's.
func (h *TenantSecurityRoutes) authorizeTenant(r *http.Request, action string) (string, error) {
	tenantID := strings.TrimSpace(chi.URLParam(r, "tenantId"))
	if tenantID == "" {
		return "", apperr.BadRequest("tenant_id is required")
	}
	if err := h.authz.CheckPermission(r.Context(), "settings", action); err != nil {
		return "", err
	}
	scope := tenant.FromContext(r.Context())
	if scope.TenantID != tenantID && !scope.IsPlatformSuperUser() {
		return "", apperr.Forbidden("tenant scope mismatch")
	}
	// The allowlist decides who can reach the whole workspace: one company's
	// admin can read it, only a workspace owner changes it.
	if action != plugincaps.ActionView && !tenant.IsTenantAdminRole(scope.Role) {
		return "", apperr.Forbidden("only a workspace owner can change sign-in security")
	}
	return tenantID, nil
}
