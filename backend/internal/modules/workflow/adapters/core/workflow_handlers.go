package core

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// errVersionRequired rejects a write that does not say which version of the
// workflow it is based on: without it a stale editor would overwrite silently.
var errVersionRequired = apperr.BadRequest("version is required: send the updatedAt the change is based on")

// ListWorkflows handles GET /{tenantId}/workflows.
func (h *HTTP) ListWorkflows(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list")
	if !h.allowWorkflow(w, r, plugincaps.ActionView) {
		return
	}
	page, size := workflowListWindow(r.URL.Query().Get("page"), r.URL.Query().Get("size"))
	total, err := h.deps.Svc.CountWorkflows(r.Context())
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	items, err := h.deps.Svc.ListWorkflows(r.Context(), page, size)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if items == nil {
		items = []wftypes.Workflow{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.ListWorkflowsResponse{
		Workflows: items,
		Meta: wftypes.ListWorkflowsMeta{
			Total: total,
			Page:  page,
			Size:  size,
		},
	})
}

// CreateWorkflow handles POST /{tenantId}/workflows.
func (h *HTTP) CreateWorkflow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "create")
	if !h.allowWorkflow(w, r, plugincaps.ActionCreate) {
		return
	}
	var req wftypes.CreateWorkflowRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Name == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("name is required"))
		return
	}
	if !isAutomationKind(req.Kind) {
		platformhttp.RespondError(w, r, errWorkflowKind)
		return
	}
	wf, err := h.deps.Svc.CreateWorkflow(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
	platformhttp.RespondJSON(w, http.StatusCreated, wf)
}

// respondByID answers a request addressed by the {id} path parameter with
// what load returns; resource names what a not-found refers to.
func (h *HTTP) respondByID(w http.ResponseWriter, r *http.Request, logAction, action string, status int, resource string, load func(id string) (any, error)) {
	logging.SetRequestLogTarget(r.Context(), "workflow", logAction)
	if !h.allowWorkflow(w, r, action) {
		return
	}
	value, err := load(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resource)
		return
	}
	platformhttp.RespondJSON(w, status, value)
}

// GetWorkflow handles GET /{tenantId}/workflows/{id}.
func (h *HTTP) GetWorkflow(w http.ResponseWriter, r *http.Request) {
	h.respondByID(w, r, "get", plugincaps.ActionView, http.StatusOK, resourceWorkflow, func(id string) (any, error) {
		wf, err := h.deps.Svc.GetWorkflow(r.Context(), id)
		if err != nil {
			return nil, err
		}
		wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
		return wf, nil
	})
}

// UpdateWorkflow handles PUT /{tenantId}/workflows/{id}.
func (h *HTTP) UpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "update")
	if !h.allowWorkflow(w, r, plugincaps.ActionEdit) {
		return
	}
	var req wftypes.UpdateWorkflowRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Name == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("name is required"))
		return
	}
	if req.Version == nil {
		platformhttp.RespondError(w, r, errVersionRequired)
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("workflow id is required"))
		return
	}
	if !isAutomationKind(req.Kind) {
		platformhttp.RespondError(w, r, errWorkflowKind)
		return
	}
	if !h.allowAutomationWrite(w, r, id) {
		return
	}
	wf, err := h.deps.Svc.UpdateWorkflow(r.Context(), id, req)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
	platformhttp.RespondJSON(w, http.StatusOK, wf)
}

// DeleteWorkflow handles DELETE /{tenantId}/workflows/{id}.
func (h *HTTP) DeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "delete")
	if !h.allowWorkflow(w, r, plugincaps.ActionDelete) || !h.allowAutomationWrite(w, r, chi.URLParam(r, "id")) {
		return
	}
	if err := h.deps.Svc.DeleteWorkflow(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SetEnabled handles PATCH /{tenantId}/workflows/{id}/enabled.
func (h *HTTP) SetEnabled(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "set_enabled")
	if !h.allowWorkflow(w, r, plugincaps.ActionEdit) {
		return
	}
	var req wftypes.SetEnabledRequest
	if err := platformhttp.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
		return
	}
	if req.Version == nil {
		platformhttp.RespondError(w, r, errVersionRequired)
		return
	}
	if !h.allowAutomationWrite(w, r, chi.URLParam(r, "id")) {
		return
	}
	updatedAt, err := h.deps.Svc.SetEnabled(r.Context(), chi.URLParam(r, "id"), req.Enabled, req.Version)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return
	}
	answer := map[string]any{"enabled": req.Enabled, "updatedAt": updatedAt}
	if req.Enabled {
		// Switched on from a list, nobody saw the designer's problems: say now
		// what only the server knows will keep the workflow from working (a
		// notify step addressed to a role nobody holds, a trigger its owner
		// may not use). The switch itself is done either way.
		if wf, err := h.deps.Svc.GetWorkflow(r.Context(), chi.URLParam(r, "id")); err == nil && wf != nil {
			wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
			if len(wf.Issues) > 0 {
				answer["issues"] = wf.Issues
			}
		}
	}
	platformhttp.RespondJSON(w, http.StatusOK, answer)
}

type executeRequest struct {
	Parameters map[string]any `json:"parameters"`
	EntityType string         `json:"entityType,omitempty"`
	EntityID   string         `json:"entityId,omitempty"`
}
