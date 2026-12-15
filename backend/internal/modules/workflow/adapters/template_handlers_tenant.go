package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type ForkTenantTemplateRequest struct {
	PlatformTemplateID string `json:"platformTemplateId"`
}

type CreateWorkflowFromTemplateRequest struct {
	TemplateKey string `json:"templateKey"`
	Name        string `json:"name,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

func (h *TemplateHTTP) ListTenantLogicTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplate(w, r, h.deps.CheckLogicView) {
		return
	}
	items, err := h.deps.Svc.ListTenantLogicTemplateRecords(templateListContext(r))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if items == nil {
		items = []wftypes.TenantLogicTemplate{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, platformhttp.PaginatedResponse[[]wftypes.TenantLogicTemplate]{
		Data: items,
		Meta: platformhttp.ListMetaForItems(len(items)),
	})
}

// ListWorkflowTemplates lists the workflow starters. They are workflows, not
// logic: whoever may view workflows reads them (as GET /canvas/templates
// already answers), and using one needs workflow:create.
func (h *TemplateHTTP) ListWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplateAction(w, r, plugincaps.ActionView) {
		return
	}
	templates, err := h.deps.Svc.ListWorkflowTemplates(r.Context())
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if templates == nil {
		templates = []wftypes.WorkflowStarterTemplate{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, platformhttp.PaginatedResponse[[]wftypes.WorkflowStarterTemplate]{
		Data: templates,
		Meta: platformhttp.ListMetaForItems(len(templates)),
	})
}

func (h *TemplateHTTP) ListTenantWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplateAction(w, r, plugincaps.ActionView) {
		return
	}
	items, err := h.deps.Svc.ListTenantWorkflowTemplateRecords(templateListContext(r))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	if items == nil {
		items = []wftypes.TenantWorkflowTemplate{}
	}
	platformhttp.RespondJSON(w, http.StatusOK, platformhttp.PaginatedResponse[[]wftypes.TenantWorkflowTemplate]{
		Data: items,
		Meta: platformhttp.ListMetaForItems(len(items)),
	})
}

func (h *TemplateHTTP) ForkLogicTemplateToTenant(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplate(w, r, h.tenantTemplateWrite) {
		return
	}
	templateID := platformhttp.DecodedURLParam(r, "templateId")
	platformID := strings.TrimPrefix(templateID, "platform:")
	t, err := h.deps.Svc.ForkPlatformLogicToTenant(r.Context(), platformID)
	if err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, t)
}

// TenantDefaultRemover removes a tenant's own default of a rule (un-pins it).
type TenantDefaultRemover interface {
	RemoveTenantLogicDefault(ctx context.Context, logicKey string) error
}

// resetTierTenant is the `tier` query value that aims a reset at the
// workspace's own default of the rule instead of the company's version.
const resetTierTenant = "tenant"

// ResetCompanyLogic handles POST /{tenantId}/logic/{logicKey}/reset. It
// deletes the company's version of the rule, so the inherited one runs again.
// With ?tier=tenant it removes the workspace's own default instead (the row
// "Pin as tenant default" wrote), which is a tenant administrator's: every
// company without its own version then runs the platform default again.
func (h *TemplateHTTP) ResetCompanyLogic(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("tier") == resetTierTenant {
		h.removeTenantLogicDefault(w, r)
		return
	}
	if !h.allowTemplate(w, r, h.deps.CheckLogicEdit) {
		return
	}
	logicKey := chi.URLParam(r, "logicKey")
	if err := h.deps.Svc.ResetCompanyLogicToInherited(r.Context(), logicKey); err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	bundle, err := h.deps.GetLogicBundle(r.Context(), logicKey)
	if apperr.IsNotFound(err) {
		// The reset worked. A rule whose default ships with the code has no
		// stored bundle to return, so report the inherited state, not a 404.
		platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"logicKey": logicKey, "inherited": true})
		return
	}
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, bundle)
}

func (h *TemplateHTTP) removeTenantLogicDefault(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplate(w, r, h.tenantTemplateWrite) {
		return
	}
	remover, ok := h.deps.Svc.(TenantDefaultRemover)
	if !ok {
		platformhttp.RespondError(w, r, apperr.Forbidden("the workspace's templates cannot be changed here"))
		return
	}
	logicKey := chi.URLParam(r, "logicKey")
	if err := remover.RemoveTenantLogicDefault(r.Context(), logicKey); err != nil {
		h.fail(w, r, err, resourceRule)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"logicKey": logicKey, "tenantDefault": false})
}

func (h *TemplateHTTP) ForkWorkflowTemplateToTenant(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplate(w, r, h.tenantTemplateWrite) {
		return
	}
	templateID := platformhttp.DecodedURLParam(r, "templateId")
	platformID := strings.TrimPrefix(templateID, "platform-wf:")
	t, err := h.deps.Svc.ForkPlatformWorkflowToTenant(r.Context(), platformID)
	if err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, t)
}

func (h *TemplateHTTP) CreateWorkflowFromTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.allowTemplateAction(w, r, plugincaps.ActionCreate) {
		return
	}
	var req CreateWorkflowFromTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if req.TemplateKey == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("templateKey is required"))
		return
	}
	// A workflow made from a template starts disabled, like every new
	// workflow: it goes live when its author switches it on.
	enabled := req.Enabled != nil && *req.Enabled
	wf, err := h.deps.Svc.CreateWorkflowFromTemplate(r.Context(), req.TemplateKey, req.Name, enabled)
	if err != nil {
		h.fail(w, r, err, resourceStarterTemplate)
		return
	}
	wftypes.DescribeForCaller(r.Context(), h.deps.Svc, wf)
	platformhttp.RespondJSON(w, http.StatusCreated, wf)
}

// tenantTemplateWrite guards a write to the tenant's template tier. A handler
// wired without the check refuses: the write reaches every company.
func (h *TemplateHTTP) tenantTemplateWrite(ctx context.Context) error {
	if h.deps.CheckTenantTemplateWrite == nil {
		return apperr.Forbidden("the workspace's templates cannot be changed here")
	}
	return h.deps.CheckTenantTemplateWrite(ctx)
}
