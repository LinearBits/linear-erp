package logic

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// ListPlatformLogicCatalog handles GET /platform/logic/catalog.
func (h *LogicHTTP) ListPlatformLogicCatalog(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformLogicRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"entries": listOrEmpty(h.deps.Svc.ListPlatformLogicCatalog(r.Context()))})
}

// GetPlatformLogicBundle handles GET /platform/logic/{logicKey}.
func (h *LogicHTTP) GetPlatformLogicBundle(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformLogicRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	bundle, err := h.deps.Svc.GetPlatformLogicBundle(r.Context(), chi.URLParam(r, "logicKey"))
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

// ValidatePlatformLogicBundle handles GET /platform/logic/validate/{logicKey}.
func (h *LogicHTTP) ValidatePlatformLogicBundle(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformLogicRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	report, err := h.deps.Svc.ValidatePlatformLogicBundle(r.Context(), chi.URLParam(r, "logicKey"))
	if err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, report)
}
