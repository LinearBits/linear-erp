package handlers

import (
	"github.com/go-chi/chi/v5"
)

// MountTemplates registers three-tier template routes on the workflow router.
func MountTemplates(r chi.Router, h *TemplateHTTP) {
	r.Get("/platform/logic/templates", h.ListPlatformLogicTemplates)
	r.Post("/platform/logic/templates", h.CreatePlatformLogicTemplate)
	r.Get("/platform/logic/templates/{id}", h.GetPlatformLogicTemplateByID)
	r.Put("/platform/logic/templates/{id}", h.UpdatePlatformLogicTemplate)
	r.Delete("/platform/logic/templates/{id}", h.DeletePlatformLogicTemplate)
	r.Get("/platform/logic/templates/{id}/revisions", h.ListPlatformLogicTemplateRevisions)
	r.Post("/platform/logic/templates/{id}/submit", h.SubmitPlatformLogicTemplate)
	r.Post("/platform/logic/templates/{id}/revisions/{revisionId}/approve", h.ApprovePlatformLogicTemplateRevision)
	r.Post("/platform/logic/templates/{id}/revisions/{revisionId}/reject", h.RejectPlatformLogicTemplateRevision)
	r.Post("/platform/logic/templates/{id}/revisions/{revisionId}/request-live-restore", h.RequestPlatformLogicTemplateLiveRestore)
	r.Get("/platform/workflow/templates", h.ListPlatformWorkflowTemplates)
	r.Post("/platform/workflow/templates", h.CreatePlatformWorkflowTemplate)
	r.Get("/platform/workflow/templates/{id}", h.GetPlatformWorkflowTemplateByID)
	r.Put("/platform/workflow/templates/{id}", h.UpdatePlatformWorkflowTemplate)
	r.Delete("/platform/workflow/templates/{id}", h.DeletePlatformWorkflowTemplate)
	r.Get("/platform/workflow/templates/{id}/revisions", h.ListPlatformWorkflowTemplateRevisions)
	r.Post("/platform/workflow/templates/{id}/submit", h.SubmitPlatformWorkflowTemplate)
	r.Post("/platform/workflow/templates/{id}/revisions/{revisionId}/approve", h.ApprovePlatformWorkflowTemplateRevision)
	r.Post("/platform/workflow/templates/{id}/revisions/{revisionId}/reject", h.RejectPlatformWorkflowTemplateRevision)
	r.Post("/platform/workflow/templates/{id}/revisions/{revisionId}/request-live-restore", h.RequestPlatformWorkflowTemplateLiveRestore)

	r.Get("/tenants/{tenantId}/logic/tenant-templates", h.ListTenantLogicTemplates)
	r.Get("/tenants/{tenantId}/workflow/templates", h.ListWorkflowTemplates)
	r.Get("/tenants/{tenantId}/workflow/tenant-templates", h.ListTenantWorkflowTemplates)
	r.Post("/tenants/{tenantId}/logic/templates/{templateId}/fork-tenant", h.ForkLogicTemplateToTenant)
	r.Post("/tenants/{tenantId}/logic/{logicKey}/reset", h.ResetCompanyLogic)
	r.Post("/tenants/{tenantId}/workflow/templates/{templateId}/fork-tenant", h.ForkWorkflowTemplateToTenant)
	r.Post("/tenants/{tenantId}/workflows/from-template", h.CreateWorkflowFromTemplate)
}
