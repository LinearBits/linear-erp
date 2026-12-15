package authhttp

import (
	"net/http"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// HandleSwitchActiveRole handles POST /auth/switch-role.
func (h *AuthHandler) HandleSwitchActiveRole(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "switch_role")

	var req struct {
		RoleType string `json:"role_type"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if strings.TrimSpace(req.RoleType) == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("role_type is required"))
		return
	}

	res, err := h.sessions.SwitchActiveRole(r.Context(), strings.TrimSpace(req.RoleType))
	if err != nil {
		logging.LogInfraWarning(r.Context(), "auth.switch_role.failed", "HandleSwitchActiveRole", "switch_role", err)
		platformhttp.RespondError(w, r, err)
		return
	}

	resp := authtypes.LoginResponse{
		AccessToken:      res.AccessToken,
		RefreshExpiresIn: int(res.RefreshExpiresIn.Seconds()),
		User:             res.User,
		TenantHost:       res.TenantHost,
		RedirectTo:       res.RedirectTo,
		Surface:          res.Surface,
	}
	// As on switch-company: a browser gets the refresh token only as the
	// HttpOnly cookie, never in the body (SEC-018).
	h.deliverRefreshToken(w, r, &resp, res.RefreshToken, res.RefreshExpiresIn)
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}
