package possessionhttp

import (
	"context"
	"net/http"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *Routes) handleGenerateDeviceLink(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "generate_device_link",
		Auth: h.auth,
	}, func(ctx context.Context, req postypes.DeviceLinkGenerateRequest) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		return h.svc.GenerateDeviceLink(ctx, scope.TenantID, req)
	})(w, r)
}

func (h *Routes) handleClaimDeviceLink(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "claim_device_link")

	var req postypes.DeviceLinkClaimRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	resp, err := h.svc.ClaimDeviceLink(r.Context(), req, clientIP(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// Set the device token as an HttpOnly cookie for the terminal.
	setDeviceTokenCookie(w, resp.DeviceToken, h.deviceCookieTTL(resp.ExpiresAt))
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

func (h *Routes) handleRevokeDeviceLink(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "revoke_device_link",
		Auth: h.auth,
	}, func(ctx context.Context, req postypes.DeviceLinkRevokeRequest) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.svc.RevokeDeviceLink(ctx, scope.TenantID, req); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})(w, r)
}

func (h *Routes) handleDeviceLinkStatus(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "pos", Action: plugincaps.ActionManage,
		LogModule: "pos_session", LogAction: "device_link_status",
		Auth: h.auth,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		scope, err := requirePosTenant(ctx)
		if err != nil {
			return nil, err
		}
		return h.svc.GetDeviceLinkStatus(ctx, scope.TenantID, r.URL.Query().Get("link_id"))
	})(w, r)
}

// handleVerifyDevice validates a device JWT without requiring a tenant session.
// The terminal calls this endpoint on every cold start; a 401 means the device
// was unbound remotely and the terminal should show the pairing screen.
func (h *Routes) handleVerifyDevice(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "verify_device")

	token := readDeviceTokenFromRequest(r)
	if token == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("device token required"))
		return
	}
	resp, err := h.svc.VerifyDevice(r.Context(), token, clientIP(r), readDeviceFingerprintFromRequest(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// Refresh the device cookie with the rotated token.
	if resp.DeviceToken != "" {
		setDeviceTokenCookie(w, resp.DeviceToken, h.deviceCookieTTL(resp.DeviceExpiresAt))
	}
	platformhttp.RespondJSON(w, 200, resp)
}

func (h *Routes) handleCashierBundle(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "cashier_bundle")

	token := readDeviceTokenFromRequest(r)
	if token == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("device token required"))
		return
	}
	resp, err := h.svc.CashierBundle(r.Context(), token, clientIP(r), readDeviceFingerprintFromRequest(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// handleDeviceMe is a lightweight cookie-authenticated endpoint that returns
// the device identity without the client needing to parse the JWT.
func (h *Routes) handleDeviceMe(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "pos_session", "device_me")

	token := readDeviceTokenFromRequest(r)
	if token == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("device token required"))
		return
	}
	resp, err := h.svc.VerifyDevice(r.Context(), token, clientIP(r), readDeviceFingerprintFromRequest(r))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"device_id":   resp.DeviceID,
		"register_id": resp.RegisterID,
		"status":      resp.Status,
	})
}
