package revisions

import (
	"net/http"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// platformFlags serves the /platform/feature-flags routes with the handlers of
// the tenant routes (flag_handlers.go).
var platformFlags = flagSurface{
	scope: "platform",
	unavailable: func(_ *HTTP, w http.ResponseWriter, _ *http.Request, action string) {
		platformhttp.RespondJSON(w, http.StatusNotImplemented, map[string]any{
			"error":   "platform feature-flag revision API is not configured",
			"action":  action,
			"enabled": false,
		})
	},
}

// ListPlatformFeatureFlagRevisions handles GET /platform/feature-flags/revisions.
func (h *HTTP) ListPlatformFeatureFlagRevisions(w http.ResponseWriter, r *http.Request) {
	h.listFlagRevisions(w, r, platformFlags)
}

// SubmitPlatformFeatureFlagBundle handles POST /platform/feature-flags/submit.
func (h *HTTP) SubmitPlatformFeatureFlagBundle(w http.ResponseWriter, r *http.Request) {
	h.submitFlagBundle(w, r, platformFlags)
}

// ApprovePlatformFeatureFlagRevision handles POST /platform/feature-flags/revisions/{revisionId}/approve.
func (h *HTTP) ApprovePlatformFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.approveFlagRevision(w, r, platformFlags)
}

// RejectPlatformFeatureFlagRevision handles POST /platform/feature-flags/revisions/{revisionId}/reject.
func (h *HTTP) RejectPlatformFeatureFlagRevision(w http.ResponseWriter, r *http.Request) {
	h.rejectFlagRevision(w, r, platformFlags)
}

// RequestPlatformFeatureFlagLiveRestore handles POST /platform/feature-flags/revisions/{revisionId}/request-live-restore.
func (h *HTTP) RequestPlatformFeatureFlagLiveRestore(w http.ResponseWriter, r *http.Request) {
	h.requestFlagLiveRestore(w, r, platformFlags)
}
