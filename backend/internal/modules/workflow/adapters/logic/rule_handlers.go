package logic

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// ListRulePlaces handles GET /{tenantId}/logic/places: every record type and
// action of the ERP a company can put a rule of its own before.
func (h *LogicHTTP) ListRulePlaces(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(string) (any, error) {
		return h.deps.Svc.ListRulePlaces(r.Context())
	})
}

// GetRuleGuide handles GET /{tenantId}/logic/{logicKey}/guide: what a rule on a
// record or an action can read and answer.
func (h *LogicHTTP) GetRuleGuide(w http.ResponseWriter, r *http.Request) {
	h.respondLogicGet(w, r, "logicKey", resourceRule, func(logicKey string) (any, error) {
		return h.deps.Svc.RuleGuide(r.Context(), logicKey)
	})
}

// TryRule handles POST /{tenantId}/logic/{logicKey}/try. Nothing is saved, so
// whoever may see the rule may try it as it is saved. One that is still being
// written is for people who may change it.
func (h *LogicHTTP) TryRule(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	var req TryRuleRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if req.Unsaved() && !platformhttp.ContinueOrRespond(w, r, h.deps.CheckLogicEdit(r.Context())) {
		return
	}
	trial, err := h.deps.Svc.TryRule(r.Context(), chi.URLParam(r, "logicKey"), req)
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, trial)
}

// UnpublishLogic handles POST /{tenantId}/logic/{logicKey}/unpublish: the rule
// stops deciding and its draft stays.
func (h *LogicHTTP) UnpublishLogic(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicPublish) {
		return
	}
	result, err := h.deps.Svc.UnpublishLogic(r.Context(), chi.URLParam(r, "logicKey"))
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, result)
}

// ListRecordDecisions handles GET /{tenantId}/logic-executions?entityType=&entityId=:
// what the company's rules decided about one record.
func (h *LogicHTTP) ListRecordDecisions(w http.ResponseWriter, r *http.Request) {
	if !h.guardLogic(w, r, h.deps.CheckLogicView) {
		return
	}
	query := r.URL.Query()
	items, err := h.deps.Svc.ListRecordDecisions(
		r.Context(), query.Get("entityType"), query.Get("entityId"), logicExecutionListLimit(query.Get("limit")),
	)
	if err != nil {
		h.fail(w, r, err, resourceExecution)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"decisions": listOrEmpty(items)})
}
