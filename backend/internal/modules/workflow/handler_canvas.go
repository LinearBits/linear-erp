package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ListCanvasTemplates handles GET /{tenantId}/canvas/templates: the company's
// saved templates, the platform and team starters and the built-in gallery,
// optionally narrowed to one tag.
func (h *Handler) ListCanvasTemplates(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list_canvas_templates")
	if err := verifyTenant(r); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	items, err := h.svc().ListTemplates(r.Context(), tag)
	if err != nil {
		respondAPIError(w, r, err)
		return
	}
	if items == nil {
		items = []wftypes.WorkflowTemplate{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.ListTemplatesResponse{Templates: items})
}

// GetTemplate handles GET /templates/{id}.
func (h *Handler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "get_template")
	if err := authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	tpl, err := h.svc().GetTemplate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		respondAPIError(w, r, namedNotFound(err, "workflow template"))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, tpl)
}

// ListTypes handles GET /types.
func (h *Handler) ListTypes(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list_types")
	if err := authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	typesJSON, err := json.Marshal(h.svc().NodeTypes(r.Context()))
	if err != nil {
		respondAPIError(w, r, fmt.Errorf("encode node types: %w", err))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, wftypes.ListNodeTypesResponse{Types: typesJSON})
}

type ListRevisionsResponse struct {
	Revisions []coderevision.Revision `json:"revisions"`
}

// ListWorkflowRevisions handles GET /{tenantId}/workflows/{id}/revisions.
func (h *Handler) ListWorkflowRevisions(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list_workflow_revisions")
	h.respondRevisions(w, r, func(ctx context.Context) ([]coderevision.Revision, error) {
		return h.svc().ListWorkflowRevisions(ctx, chi.URLParam(r, "id"))
	})
}

// ListPendingWorkflowRevisions handles GET /{tenantId}/workflows/revisions/pending.
func (h *Handler) ListPendingWorkflowRevisions(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "workflow", "list_pending_workflow_revisions")
	h.respondRevisions(w, r, h.svc().ListPendingWorkflowRevisions)
}

func (h *Handler) respondRevisions(w http.ResponseWriter, r *http.Request, list func(context.Context) ([]coderevision.Revision, error)) {
	if err := verifyTenant(r); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := authorizationPort().CheckPermission(r.Context(), resource, plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	revisions, err := list(r.Context())
	if err != nil {
		respondAPIError(w, r, namedNotFound(err, resource))
		return
	}
	if revisions == nil {
		revisions = []coderevision.Revision{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, ListRevisionsResponse{Revisions: revisions})
}
