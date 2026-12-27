package logic

import (
	"context"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// idempotencyKeyRe accepts UUID-style keys and alphanumeric slugs (hyphens and underscores allowed).
var idempotencyKeyRe = regexp.MustCompile(`^[a-zA-Z0-9\-_]+$`)

// SimulateLogic handles POST /{tenantId}/logic/{logicKey}/simulate: whoever may
// see a rule may try it as it is saved. The steps of one that has more than its
// table look up costs and customers themselves, so trying that one is for people
// who may change it.
func (h *LogicHTTP) SimulateLogic(w http.ResponseWriter, r *http.Request) {
	allow := h.deps.CheckLogicEdit
	if only := h.deps.OnlyATable; only != nil && only(chi.URLParam(r, "logicKey")) {
		allow = h.deps.CheckLogicView
	}
	h.runLogic(w, r, allow, false)
}

// ExecuteLogic handles POST /{tenantId}/logic/{logicKey}/execute (production path).
func (h *LogicHTTP) ExecuteLogic(w http.ResponseWriter, r *http.Request) {
	h.runLogic(w, r, h.deps.CheckLogicEdit, true)
}

func (h *LogicHTTP) runLogic(w http.ResponseWriter, r *http.Request, allow func(context.Context) error, requirePublished bool) {
	if !h.guardLogic(w, r, allow) {
		return
	}
	var req SimulateLogicRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	logicKey := chi.URLParam(r, "logicKey")
	res, err := h.deps.Svc.ExecuteLogic(r.Context(), logicKey, ExecuteLogicRequest{
		Input:            req.Input,
		TableID:          req.TableID,
		RequirePublished: requirePublished,
	})
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, res)
}

// ListLogicExecutions handles GET /{tenantId}/logic/{logicKey}/executions.
func (h *LogicHTTP) ListLogicExecutions(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	limit := logicExecutionListLimit(r.URL.Query().Get("limit"))
	items, err := h.deps.Svc.ListLogicExecutions(r.Context(), chi.URLParam(r, "logicKey"), limit)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"executions": listOrEmpty(items)})
}

// respondLogicGet answers a read addressed by one path parameter; resource
// names what a not-found refers to.
func (h *LogicHTTP) respondLogicGet(w http.ResponseWriter, r *http.Request, param, resource string, load func(id string) (any, error)) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	value, err := load(chi.URLParam(r, param))
	if err != nil {
		h.fail(w, r, err, resource)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, value)
}

// GetLogicExecution handles GET /{tenantId}/logic-executions/{id}.
func (h *LogicHTTP) GetLogicExecution(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "id", resourceExecution, func(id string) (any, error) {
		return h.deps.Svc.GetLogicExecution(r.Context(), id)
	})
}

// GetLogicBundle handles GET /{tenantId}/logic/{logicKey}.
func (h *LogicHTTP) GetLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(logicKey string) (any, error) {
		return h.deps.Svc.GetLogicBundle(r.Context(), logicKey)
	})
}

// PatchLogicEntityLinks handles PATCH /{tenantId}/logic/{logicKey}/entity-links.
func (h *LogicHTTP) PatchLogicEntityLinks(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req UpdateLogicEntityLinksRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.EntityTypes == nil {
		h.deps.RespondErr(w, r, apperr.Validation(`"entityTypes" is required; send an empty list to unlink the rule from every record type`))
		return
	}
	bundle, err := h.deps.Svc.UpdateLogicEntityLinks(r.Context(), chi.URLParam(r, "logicKey"), *req.EntityTypes)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// UpsertLogicGraph handles PUT /{tenantId}/logic/{logicKey}/graph.
func (h *LogicHTTP) UpsertLogicGraph(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req UpsertLogicGraphRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	bundle, err := h.deps.Svc.UpsertLogicGraph(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// ResetLogicSteps handles POST /{tenantId}/logic/{logicKey}/steps/reset: the
// rule gets the ERP's own steps back and keeps its table. The body is optional.
func (h *LogicHTTP) ResetLogicSteps(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req ResetLogicStepsRequest
	if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	bundle, err := h.deps.Svc.ResetLogicSteps(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// PublishLogic handles POST /{tenantId}/logic/{logicKey}/publish. The body is
// optional. A rule that fails its publish checks is a 422 whose error details
// carry the validation report.
func (h *LogicHTTP) PublishLogic(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicPublish) {
		return
	}
	var req PublishLogicRequest
	if err := platformhttp.DecodeOptionalJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	result, err := h.deps.Svc.PublishLogic(r.Context(), chi.URLParam(r, "logicKey"), req.ChangeSummary)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, result)
}

// ListLogicRevisions handles GET /{tenantId}/logic/{logicKey}/revisions.
func (h *LogicHTTP) ListLogicRevisions(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	revisions, err := h.deps.Svc.ListLogicRevisions(r.Context(), chi.URLParam(r, "logicKey"))
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"revisions": listOrEmpty(revisions)})
}

// ListLogicTemplates handles GET /{tenantId}/logic/templates.
func (h *LogicHTTP) ListLogicTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	templates, err := h.deps.Svc.ListLogicTemplates(r.Context())
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"templates": listOrEmpty(templates)})
}

// ExportLogicBundle handles GET /{tenantId}/logic/{logicKey}/export.
func (h *LogicHTTP) ExportLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(logicKey string) (any, error) {
		return h.deps.Svc.ExportLogicBundle(r.Context(), logicKey)
	})
}

// ImportLogicBundle handles POST /{tenantId}/logic/{logicKey}/import.
func (h *LogicHTTP) ImportLogicBundle(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var payload LogicBundleExport
	if err := h.deps.DecodeJSON(r, &payload); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	bundle, err := h.deps.Svc.ImportLogicBundle(r.Context(), chi.URLParam(r, "logicKey"), payload)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// SaveLogicBundleTemplate handles POST /{tenantId}/logic/{logicKey}/templates.
func (h *LogicHTTP) SaveLogicBundleTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req SaveLogicBundleTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	tpl, err := h.deps.Svc.SaveLogicBundleTemplate(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, tpl)
}

// InstallLogicTemplate handles POST /{tenantId}/logic/templates/{templateId}/install.
func (h *LogicHTTP) InstallLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	templateID := platformhttp.DecodedURLParam(r, "templateId")
	bundle, err := h.deps.Svc.InstallLogicTemplate(r.Context(), templateID)
	if err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// UpdateLogicTemplate handles PATCH /{tenantId}/logic/templates/{templateId}.
func (h *LogicHTTP) UpdateLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req UpdateLogicBundleTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	templateID := platformhttp.DecodedURLParam(r, "templateId")
	tpl, err := h.deps.Svc.UpdateLogicTemplate(r.Context(), templateID, req)
	if err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, tpl)
}

// DeleteLogicTemplate handles DELETE /{tenantId}/logic/templates/{templateId}.
func (h *LogicHTTP) DeleteLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	templateID := platformhttp.DecodedURLParam(r, "templateId")
	if err := h.deps.Svc.DeleteLogicTemplate(r.Context(), templateID); err != nil {
		h.fail(w, r, err, resourceTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// ValidateLogicBundle handles GET /{tenantId}/logic/{logicKey}/validate.
func (h *LogicHTTP) ValidateLogicBundle(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(logicKey string) (any, error) {
		return h.deps.Svc.ValidateLogicBundle(r.Context(), logicKey)
	})
}

// GetLogicPlatformDefault handles GET /{tenantId}/logic/{logicKey}/platform-default.
func (h *LogicHTTP) GetLogicPlatformDefault(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(logicKey string) (any, error) {
		return h.deps.Svc.GetPlatformLogicBundle(r.Context(), logicKey)
	})
}
