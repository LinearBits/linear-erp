package workflow

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// GetPublicSharedWorkflow handles GET /workflow/share/{token} (unauthenticated, read-only).
func (h *Handler) GetPublicSharedWorkflow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "public_share")
	token := chi.URLParam(r, "token")
	if token == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("share token is required"))
		return
	}
	payload, err := h.svc().GetPublicWorkflowByShareToken(r.Context(), token)
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	// Bare payload, not the {data: ...} envelope (publicWorkflowFetch uses
	// unwrapEnvelope: false).
	platformhttp.WriteJSON(w, http.StatusOK, payload)
}
