package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type submitRevisionRequest struct {
	ChangeSummary string `json:"changeSummary"`
}

type rejectRevisionRequest struct {
	Reason string `json:"reason"`
}

func (h *TemplateHTTP) ListPlatformLogicTemplateRevisions(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("missing id"))
		return
	}
	revisions, err := h.deps.Svc.ListPlatformLogicTemplateRevisions(r.Context(), id)
	if err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	if revisions == nil {
		revisions = []coderevision.Revision{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": revisions})
}

func (h *TemplateHTTP) SubmitPlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req submitRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("missing id"))
		return
	}
	rev, err := h.deps.Svc.SubmitPlatformLogicTemplate(r.Context(), id, req.ChangeSummary)
	if err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}

func (h *TemplateHTTP) ApprovePlatformLogicTemplateRevision(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.ApprovePlatformLogicTemplateRevision(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"))
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) RejectPlatformLogicTemplateRevision(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req rejectRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.deps.Svc.RejectPlatformLogicTemplateRevision(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.Reason)
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, rev)
}

func (h *TemplateHTTP) RequestPlatformLogicTemplateLiveRestore(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req submitRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.deps.Svc.RequestPlatformLogicTemplateLiveRestore(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.ChangeSummary)
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}

func (h *TemplateHTTP) ListPlatformWorkflowTemplateRevisions(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	revisions, err := h.deps.Svc.ListPlatformWorkflowTemplateRevisions(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	if revisions == nil {
		revisions = []coderevision.Revision{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": revisions})
}

func (h *TemplateHTTP) SubmitPlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req submitRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.deps.Svc.SubmitPlatformWorkflowTemplate(r.Context(), chi.URLParam(r, "id"), req.ChangeSummary)
	if err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}

func (h *TemplateHTTP) ApprovePlatformWorkflowTemplateRevision(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.ApprovePlatformWorkflowTemplateRevision(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"))
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) RejectPlatformWorkflowTemplateRevision(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req rejectRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.deps.Svc.RejectPlatformWorkflowTemplateRevision(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.Reason)
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, rev)
}

func (h *TemplateHTTP) RequestPlatformWorkflowTemplateLiveRestore(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req submitRevisionRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	rev, err := h.deps.Svc.RequestPlatformWorkflowTemplateLiveRestore(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "revisionId"), req.ChangeSummary)
	if err != nil {
		h.fail(w, r, err, resourceTemplateRevision)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, rev)
}
