package core

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (h *HTTP) GetEndpointTrigger(w http.ResponseWriter, r *http.Request) {
	if !h.allowTrigger(w, r, h.deps.AuthView) {
		return
	}
	row, err := h.deps.Svc.GetEndpointTrigger(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceEndpointTrigger)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{
		"workflowId": row.WorkflowID,
		"endpointId": row.EndpointID,
		"active":     row.Active,
		"createdAt":  row.CreatedAt,
		"updatedAt":  row.UpdatedAt,
	})
}

// RotateWebhookSecret handles POST /{tenantId}/workflows/{id}/webhook-secret.
// It issues the signing secret of the workflow's HTTP webhook and
// returns it in this response only; a previously issued secret stops working.
func (h *HTTP) RotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	if !h.allowWorkflow(w, r, plugincaps.ActionManage) {
		return
	}
	id := chi.URLParam(r, "id")
	wf, err := h.deps.Svc.GetWorkflow(r.Context(), id)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	if wf == nil {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("workflow not found"))
		return
	}
	if !httpTrigger(wf) {
		platformhttp.RespondError(w, r, apperr.Validation("only a workflow that starts from an HTTP webhook has a signing secret"))
		return
	}
	secret, err := h.deps.Svc.RotateWebhookSecret(r.Context(), id)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"workflowId": id, "secret": secret})
}
