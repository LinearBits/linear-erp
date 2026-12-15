package core

import (
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// The automation routes write automations only. A logic rule's draft row is
// the company's, changed under the logic permissions through the logic
// routes; the owner check that guards an automation does not apply to it. Let
// through here, an edit-only caller could rewrite a rule, or turn it into an
// automation that runs in the name of whoever created the rule.
var (
	errLogicDocument = apperr.BadRequest("this document is a logic rule; edit it in the logic editor")
	errWorkflowKind  = apperr.BadRequest(`kind must be "workflow" or "automation"`)
)

func isAutomationKind(kind string) bool {
	switch strings.TrimSpace(kind) {
	case "", "workflow", "automation":
		return true
	}
	return false
}

// allowAutomationWrite answers the request and returns false unless the
// workflow id addresses is an automation the caller can see.
func (h *HTTP) allowAutomationWrite(w http.ResponseWriter, r *http.Request, id string) bool {
	wf, err := h.deps.Svc.GetWorkflow(r.Context(), id)
	if err != nil {
		h.fail(w, r, err, resourceWorkflow)
		return false
	}
	if wf != nil && !isAutomationKind(wf.Kind) {
		platformhttp.RespondError(w, r, errLogicDocument)
		return false
	}
	return true
}
