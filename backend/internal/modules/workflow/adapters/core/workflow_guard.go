package core

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// allowTrigger gates the trigger-binding routes of one workflow: tenant match,
// the given permission, and sight of the workflow itself. A binding is part of
// its workflow (a bot binding even opens a public entry point to it), so a
// caller who may not open a private workflow may not read or change its
// bindings either.
func (h *HTTP) allowTrigger(w http.ResponseWriter, r *http.Request, auth func(*http.Request) error) bool {
	if err := h.deps.VerifyTenant(r); err != nil {
		h.deps.RespondErr(w, r, err)
		return false
	}
	if err := auth(r); err != nil {
		h.deps.RespondErr(w, r, err)
		return false
	}
	wf, err := h.deps.Svc.GetWorkflow(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return false
	}
	if wf == nil {
		platformhttp.RespondError(w, r, apperr.NotFoundMsg("workflow not found"))
		return false
	}
	return true
}

func (h *HTTP) allowWorkflow(w http.ResponseWriter, r *http.Request, action string) bool {
	if !platformhttp.ContinueOrRespond(w, r, h.deps.VerifyTenant(r)) {
		return false
	}
	if action == "" {
		return true
	}
	return platformhttp.ContinueOrRespond(w, r, h.deps.Guard(r, action))
}

func workflowListWindow(pageRaw, sizeRaw string) (int, int) {
	page, _ := strconv.Atoi(pageRaw)
	size, _ := strconv.Atoi(sizeRaw)
	if size <= 0 {
		size = 20
	}
	if size > 200 {
		size = 200
	}
	if page <= 0 {
		page = 1
	}
	return page, size
}
