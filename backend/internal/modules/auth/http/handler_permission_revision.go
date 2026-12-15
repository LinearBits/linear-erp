package authhttp

import (
	"net/http"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// HandlePermissionRevision returns the JWT permissions hash as an opaque revision etag.
// Clients use this to bust permission caches when RBAC policy changes.
func (h *AuthHandler) HandlePermissionRevision(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "permission_revision")
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}

	revision := platformauth.FormatPermissionRevision(platformauth.PermissionRevisionBaseFromClaims(claims))

	platformhttp.RespondJSON(w, http.StatusOK, map[string]string{
		"revision":            revision,
		"permission_revision": revision,
		"etag":                revision,
	})
}
