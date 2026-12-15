package authhttp

import (
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HandleSessionPolicy returns role-based session idle timeout from the logic engine.
func (h *AuthHandler) HandleSessionPolicy(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "session_policy")
	if platformhttp.UserFromContext(r.Context()) == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}

	scope := tenant.FromContext(r.Context())
	role := scope.Role
	if role == "" {
		if claims := platformhttp.UserFromContext(r.Context()); claims != nil {
			role = claims.Role
		}
	}

	policy := h.sessions.ResolveSessionIdleTimeout(r.Context(), role)
	platformhttp.RespondJSON(w, http.StatusOK, policy)
}
