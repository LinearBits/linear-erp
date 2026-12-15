package authhttp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PersonOnly wraps a route that acts on the caller's own account. An API key
// authenticates a company integration and has no account: such a route
// answered 404 or 500 ("user not found") and logged a server error.
func PersonOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if claims := platformhttp.UserFromContext(r.Context()); claims != nil && strings.HasPrefix(claims.UserID, "apikey:") {
			platformhttp.RespondError(w, r, apperr.Forbidden("API keys have no user account; sign in with an account"))
			return
		}
		next(w, r)
	}
}

func (h *AuthHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "me")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	// An API key authenticates a company integration, not a person: there is
	// no account to describe (and the lookup logged a 404 as a server error).
	if strings.HasPrefix(claims.UserID, "apikey:") {
		platformhttp.RespondError(w, r, apperr.Forbidden("API keys have no user profile; sign in with an account"))
		return
	}

	user, err := h.users.GetCurrentUser(r.Context(), claims.UserID)
	if err != nil {
		level := slog.LevelError
		if logging.IsContextCanceled(err) {
			level = slog.LevelInfo
		}
		logging.InfraEvent(
			r.Context(), level, "auth.me.get_user_failed",
			slog.String("user_id", claims.UserID),
			logging.ErrorAttr(err),
		)
		platformhttp.RespondError(w, r, err)
		return
	}

	view := *user
	user = &view
	user.RoleType = claims.Role
	user.BaseRoleType = claims.BaseRoleType
	currentSession := map[string]any{}
	if len(user.CurrentSession) > 0 {
		if err := json.Unmarshal(user.CurrentSession, &currentSession); err != nil {
			logging.InfraEvent(
				r.Context(), slog.LevelError, "auth.me.current_session_corrupt",
				slog.String("user_id", claims.UserID),
				logging.ErrorAttr(err),
			)
			currentSession = map[string]any{}
		}
	}
	if currentSession == nil {
		currentSession = map[string]any{}
	}
	currentSession["tenant_id"] = claims.TenantID
	currentSession["company_id"] = claims.CompanyID
	currentSession["role_type"] = claims.Role
	currentSession["role_id"] = claims.RoleID
	currentSession["base_role_type"] = claims.BaseRoleType
	sessionJSON, err := json.Marshal(currentSession)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("encode current session", err))
		return
	}
	user.CurrentSession = sessionJSON

	scope := tenant.FromContext(r.Context())
	user.ImpersonatorID = scope.ImpersonatorID
	user.ImpersonatorRole = scope.ImpersonatorRole

	platformhttp.RespondJSON(w, http.StatusOK, user)
}

func (h *AuthHandler) HandleUpdateMe(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "update_me")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}

	var req authtypes.UpdateCurrentUserRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	user, err := h.users.UpdateCurrentUser(r.Context(), claims.UserID, req)
	if err != nil {
		level := slog.LevelError
		if logging.IsContextCanceled(err) {
			level = slog.LevelInfo
		}
		logging.InfraEvent(
			r.Context(), level, "auth.me.update_failed",
			slog.String("user_id", claims.UserID),
			logging.ErrorAttr(err),
		)
		platformhttp.RespondError(w, r, err)
		return
	}

	platformhttp.RespondJSON(w, http.StatusOK, user)
}

func (h *AuthHandler) HandleChangePassword(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "change_password")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if req.OldPassword == "" || req.NewPassword == "" {
		platformhttp.RespondError(w, r, apperr.Validation("old_password and new_password are required"))
		return
	}
	if err := h.credentials.ChangePassword(r.Context(), claims.UserID, req.OldPassword, req.NewPassword); err != nil {
		logging.InfraEvent(
			r.Context(), slog.LevelWarn, "auth.change_password.failed",
			logging.ErrorAttr(err),
			slog.String("user_id", claims.UserID),
			slog.String(logging.FieldFailureLocation, "HandleChangePassword"),
			slog.String(logging.FieldFailureStep, "change_password"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
		)
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"changed": true})
}

// HandleDeveloperMode handles PUT /users/me/developer-mode for the caller.
func (h *AuthHandler) HandleDeveloperMode(w http.ResponseWriter, r *http.Request) {
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.users.SetDeveloperMode(r.Context(), claims.UserID, req.Enabled); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]bool{"developer_mode": req.Enabled})
}
