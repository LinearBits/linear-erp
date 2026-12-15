package authhttp

import (
	"net/http"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// HandleSwitchCompany handles POST /auth/switch-company.
func (h *AuthHandler) HandleSwitchCompany(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "switch_company")

	var req struct {
		CompanyID string `json:"company_id"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	companyID := strings.TrimSpace(req.CompanyID)
	if companyID == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("company_id is required"))
		return
	}

	res, err := h.sessions.SwitchCompany(r.Context(), companyID)
	if err != nil {
		logging.LogInfraWarning(r.Context(), "auth.switch_company.failed", "HandleSwitchCompany", "switch_company", err)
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
	// Browsers get the switched session's refresh token only as the HttpOnly
	// cookie (SEC-018); the native app gets it in the body.
	h.deliverRefreshToken(w, r, &resp, res.RefreshToken, res.RefreshExpiresIn)
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}
