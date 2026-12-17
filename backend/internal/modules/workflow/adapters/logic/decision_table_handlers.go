package logic

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// ListLogicCatalog handles GET /{tenantId}/logic/catalog.
func (h *LogicHTTP) ListLogicCatalog(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	// A catalog that could not be read is an error, never a list of drafts.
	entries, err := h.deps.Svc.ListLogicCatalogFiltered(r.Context(), r.URL.Query().Get("entityType"))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"entries": listOrEmpty(entries)})
}

// ListAllDecisionTables handles GET /{tenantId}/decision-tables.
func (h *LogicHTTP) ListAllDecisionTables(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	items, err := h.deps.Svc.ListAllDecisionTables(r.Context())
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"decisionTables": listOrEmpty(items)})
}

// ListDecisionTables handles GET /{tenantId}/logic/{logicKey}/decision-tables.
func (h *LogicHTTP) ListDecisionTables(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	items, err := h.deps.Svc.ListDecisionTables(r.Context(), chi.URLParam(r, "logicKey"))
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"decisionTables": listOrEmpty(items)})
}

// CreateDecisionTable handles POST /{tenantId}/logic/{logicKey}/decision-tables.
func (h *LogicHTTP) CreateDecisionTable(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req UpsertDecisionTableRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	dt, err := h.deps.Svc.CreateDecisionTable(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, dt)
}

// GetDecisionTable handles GET /{tenantId}/decision-tables/{id}.
func (h *LogicHTTP) GetDecisionTable(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "id", resourceDecisionTable, func(id string) (any, error) {
		return h.deps.Svc.GetDecisionTable(r.Context(), id)
	})
}

// UpdateDecisionTable handles PUT /{tenantId}/decision-tables/{id}.
func (h *LogicHTTP) UpdateDecisionTable(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req UpsertDecisionTableRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	dt, err := h.deps.Svc.UpdateDecisionTable(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceDecisionTable)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, dt)
}

// DeleteDecisionTable handles DELETE /{tenantId}/decision-tables/{id}.
func (h *LogicHTTP) DeleteDecisionTable(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	if err := h.deps.Svc.DeleteDecisionTable(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err, resourceDecisionTable)
		return
	}
	platformhttp.RespondNoContent(w)
}

// EvaluateDecisionDraft handles POST /{tenantId}/logic/{logicKey}/decision-tables/evaluate:
// a decision document as the editor holds it, evaluated with its trace and
// nothing stored, so an author sees the path a change takes before saving it.
//
// Only editors may: the document is the caller's own, so evaluating it costs
// what the caller makes it cost.
func (h *LogicHTTP) EvaluateDecisionDraft(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicEdit) {
		return
	}
	var req EvaluateDecisionDraftRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	res, err := h.deps.Svc.EvaluateDecisionDraft(r.Context(), chi.URLParam(r, "logicKey"), req.Content, req.Input)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, res)
}

// EvaluateDecisionTable handles POST /{tenantId}/decision-tables/{id}/evaluate.
func (h *LogicHTTP) EvaluateDecisionTable(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	var req EvaluateDecisionTableRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.Input == nil {
		req.Input = map[string]any{}
	}
	res, err := h.deps.Svc.EvaluateDecisionTable(r.Context(), chi.URLParam(r, "id"), req.Input)
	if err != nil {
		h.fail(w, r, err, resourceDecisionTable)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, res)
}
