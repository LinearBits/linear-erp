package possessionhttp

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func errInvalidScope() error {
	return apperr.Unauthorized("missing tenant scope")
}

func requirePosTenant(ctx context.Context) (tenant.Scope, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		return tenant.Scope{}, errInvalidScope()
	}
	return scope, nil
}

// Routes exposes the POS session REST endpoints. It is mounted twice:
//   - under the authenticated tenant router for admin-initiated operations
//     (device bind/unbind, device links, tenant security).
//   - under the public router for the cashier-login endpoint, which validates
//     a device JWT in lieu of a tenant-scoped session.
type Routes struct {
	svc  postypes.Service
	auth plugincaps.AuthorizationPort
}

func NewRoutes(svc postypes.Service, auth plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, auth: auth}
}

// MountAuthenticated registers routes that require a tenant-scoped user JWT
// (admin or pos_admin role). These mutate enrollment + device state.
func (h *Routes) MountAuthenticated(r chi.Router) {
	r.Post("/pos/device/bind", h.handleBindDevice)
	r.Post("/pos/device/unbind", h.handleUnbindDevice)

	// Device Link endpoints (admin-initiated)
	r.Post("/auth/device-link/generate", h.handleGenerateDeviceLink)
	r.Post("/auth/device-link/revoke", h.handleRevokeDeviceLink)
	r.Get("/auth/device-link/status", h.handleDeviceLinkStatus)

	// Bound device administration
	r.Get("/pos/devices", h.handleListDevices)

	// Tenant security configuration
	r.Get("/pos/tenant-security", h.handleGetTenantSecurity)
	r.Put("/pos/tenant-security", h.handleUpdateTenantSecurity)
}

// MountPublic registers the cashier-login endpoint that is reachable without
// a tenant-scoped JWT. Authentication for this route comes from a valid
// device JWT carried in an HttpOnly cookie or the request body.
func (h *Routes) MountPublic(r chi.Router) {
	r.Post("/pos/sessions/cashier-login", h.handleCashierLogin)
	r.Post("/pos/sessions/cashier-logout", h.handleCashierLogout)
	r.Post("/pos/sessions/cashier-refresh", h.handleCashierRefresh)
	r.Post("/pos/sessions/clock", h.handleStaffClock)

	// Device Link claim (public — the pairing token IS the auth)
	r.Post("/auth/device-link/claim", h.handleClaimDeviceLink)

	// Device verify — used by the POS standalone app on cold start.
	// The device JWT is the sole auth; no tenant session required.
	r.Post("/pos/device/verify", h.handleVerifyDevice)
	r.Post("/pos/device/cashier-bundle", h.handleCashierBundle)

	// Cookie-authenticated device info endpoint — lightweight alternative
	// to parsing the JWT on the client.
	r.Get("/pos/device/me", h.handleDeviceMe)
}

func (h *Routes) handleBindDevice(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "bind_device")

	scope, err := requirePosTenant(r.Context())
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.auth.CheckPermission(r.Context(), "pos", plugincaps.ActionManage); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req postypes.BindDeviceRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	resp, err := h.svc.BindDevice(r.Context(), scope.TenantID, scope.UserID, req, clientIP(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// Set the device token as an HttpOnly cookie for the terminal.
	setDeviceTokenCookie(w, resp.DeviceToken, h.deviceCookieTTL(resp.ExpiresAt))
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *Routes) handleUnbindDevice(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "unbind_device")

	scope, err := requirePosTenant(r.Context())
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.auth.CheckPermission(r.Context(), "pos", plugincaps.ActionManage); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req postypes.UnbindDeviceRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.svc.UnbindDevice(r.Context(), scope.TenantID, scope.CompanyID, req.DeviceID); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// Only the terminal that was unbound loses its cookie: an admin browser
	// that is itself a till keeps its own pairing when it unbinds another.
	if deviceIDFromToken(readDeviceTokenFromRequest(r)) == strings.TrimSpace(req.DeviceID) {
		clearDeviceTokenCookie(w)
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Routes) handleCashierLogin(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "cashier_login")

	var req postypes.CashierLoginRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	req.DeviceToken = readDeviceTokenFromRequest(r)
	req.Fingerprint = readDeviceFingerprintFromRequest(r)
	resp, err := h.svc.CashierLogin(r.Context(), req, clientIP(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// Refresh the device cookie with the rotated token.
	if resp.DeviceToken != "" {
		setDeviceTokenCookie(w, resp.DeviceToken, h.deviceCookieTTL(resp.DeviceExpiresAt))
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *Routes) handleStaffClock(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "staff_clock")

	var req postypes.StaffClockRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	req.DeviceToken = readDeviceTokenFromRequest(r)
	req.Fingerprint = readDeviceFingerprintFromRequest(r)
	resp, err := h.svc.ClockStaff(r.Context(), req, clientIP(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *Routes) handleCashierLogout(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "cashier_logout")

	var req postypes.CashierLogoutRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.svc.CashierLogout(r.Context(), req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// The terminal stays paired: its device cookie outlives the cashier.
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Routes) handleCashierRefresh(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "cashier_refresh")

	var req postypes.CashierRefreshRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	req.DeviceToken = readDeviceTokenFromRequest(r)
	req.Fingerprint = readDeviceFingerprintFromRequest(r)
	resp, err := h.svc.CashierRefresh(r.Context(), req, clientIP(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *Routes) handleListDevices(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "list_devices",
		Auth: h.auth,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		// Company-bound admins may only list their own company's devices: force the
		// scope from the JWT and ignore any client-supplied company_id (IDOR fix).
		// Tenant-wide admins (empty CompanyID) may still filter via the query param.
		companyID := scope.CompanyID
		if companyID == "" {
			companyID = r.URL.Query().Get("company_id")
		}
		items, err := h.svc.ListDevices(pagination.WithQuery(ctx, r.URL.Query()), scope.TenantID, companyID)
		if err != nil {
			return nil, err
		}
		return postypes.DeviceListResponse{Devices: items}, nil
	})(w, r)
}

// deviceCookieTTL is the device cookie's max-age: the time left on the device
// token it carries (expiresAt, epoch seconds), which follows the tenant's
// device lifetime. With the server default alone, a tenant's longer lifetime
// lost the cookie at the default while the token was still valid.
func (h *Routes) deviceCookieTTL(expiresAt int64) time.Duration {
	if expiresAt > 0 {
		if ttl := time.Until(time.Unix(expiresAt, 0)); ttl > 0 {
			return ttl
		}
	}
	return h.svc.DeviceTTL()
}

// ── Tenant Security Configuration ──────────────────────────────────────

func (h *Routes) handleGetTenantSecurity(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "get_tenant_security",
		Auth: h.auth,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		return h.svc.GetTenantSecurity(ctx, scope.TenantID)
	})(w, r)
}

func (h *Routes) handleUpdateTenantSecurity(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "update_tenant_security",
		Auth: h.auth,
	}, func(ctx context.Context, req postypes.TenantSecurityRequest) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		return h.svc.UpdateTenantSecurity(ctx, scope.TenantID, scope.UserID, req)
	})(w, r)
}
