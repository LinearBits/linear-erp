package workflow

import (
	"net/http"

	workflowhandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters"
)

type templateHTTPHandler func(*workflowhandlers.TemplateHTTP, http.ResponseWriter, *http.Request)

func (h *Handler) forwardTemplateHTTP(w http.ResponseWriter, r *http.Request, fn templateHTTPHandler) {
	fn(h.templateHTTP(), w, r)
}

func (h *Handler) ListPlatformLogicTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ListPlatformLogicTemplates)
}

func (h *Handler) CreatePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).CreatePlatformLogicTemplate)
}

func (h *Handler) GetPlatformLogicTemplateByID(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).GetPlatformLogicTemplateByID)
}

func (h *Handler) UpdatePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).UpdatePlatformLogicTemplate)
}

func (h *Handler) DeletePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).DeletePlatformLogicTemplate)
}

func (h *Handler) ListPlatformWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ListPlatformWorkflowTemplates)
}

func (h *Handler) CreatePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).CreatePlatformWorkflowTemplate)
}

func (h *Handler) GetPlatformWorkflowTemplateByID(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).GetPlatformWorkflowTemplateByID)
}

func (h *Handler) UpdatePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).UpdatePlatformWorkflowTemplate)
}

func (h *Handler) DeletePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).DeletePlatformWorkflowTemplate)
}

func (h *Handler) ListTenantLogicTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ListTenantLogicTemplates)
}

func (h *Handler) ListWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ListWorkflowTemplates)
}

func (h *Handler) ListTenantWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ListTenantWorkflowTemplates)
}

func (h *Handler) ForkLogicTemplateToTenant(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ForkLogicTemplateToTenant)
}

func (h *Handler) ResetCompanyLogic(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ResetCompanyLogic)
}

func (h *Handler) ForkWorkflowTemplateToTenant(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).ForkWorkflowTemplateToTenant)
}

func (h *Handler) CreateWorkflowFromTemplate(w http.ResponseWriter, r *http.Request) {
	h.forwardTemplateHTTP(w, r, (*workflowhandlers.TemplateHTTP).CreateWorkflowFromTemplate)
}
