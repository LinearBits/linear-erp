package workflow

import (
	"github.com/go-chi/chi/v5"

	workflowhandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// Mount registers all authenticated workflow routes on the given chi router.
func (h *Handler) Mount(r chi.Router) {
	workflowhandlers.MountCore(r, h)
	workflowhandlers.MountTemplates(r, h.TemplateHTTP())
	r.Post("/ws-ticket", platformhttp.HandleIssueWSTicket)
}
