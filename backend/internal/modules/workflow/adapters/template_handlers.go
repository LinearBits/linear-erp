package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

func templateListContext(r *http.Request) context.Context {
	return pagination.WithQuery(r.Context(), r.URL.Query())
}

// TemplateService is the template API surface used by HTTP handlers.
type TemplateService interface {
	ListPlatformLogicTemplates(ctx context.Context) ([]wftypes.PlatformLogicTemplate, error)
	CreatePlatformLogicTemplate(ctx context.Context, req workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error)
	UpdatePlatformLogicTemplate(ctx context.Context, id string, req workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error)
	SubmitPlatformLogicTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error)
	ApprovePlatformLogicTemplateRevision(ctx context.Context, id, revisionID string) (*wftypes.PlatformLogicTemplate, error)
	RejectPlatformLogicTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error)
	ListPlatformLogicTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error)
	RequestPlatformLogicTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error)
	DeletePlatformLogicTemplate(ctx context.Context, id string) error
	ListPlatformWorkflowTemplates(ctx context.Context) ([]wftypes.PlatformWorkflowTemplate, error)
	CreatePlatformWorkflowTemplate(ctx context.Context, req workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error)
	UpdatePlatformWorkflowTemplate(ctx context.Context, id string, req workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error)
	SubmitPlatformWorkflowTemplate(ctx context.Context, id, summary string) (*coderevision.Revision, error)
	ApprovePlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID string) (*wftypes.PlatformWorkflowTemplate, error)
	RejectPlatformWorkflowTemplateRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error)
	ListPlatformWorkflowTemplateRevisions(ctx context.Context, id string) ([]coderevision.Revision, error)
	RequestPlatformWorkflowTemplateLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error)
	DeletePlatformWorkflowTemplate(ctx context.Context, id string) error
	ListTenantLogicTemplateRecords(ctx context.Context) ([]wftypes.TenantLogicTemplate, error)
	ListTenantWorkflowTemplateRecords(ctx context.Context) ([]wftypes.TenantWorkflowTemplate, error)
	ListWorkflowTemplates(ctx context.Context) ([]wftypes.WorkflowStarterTemplate, error)
	ForkPlatformLogicToTenant(ctx context.Context, platformTemplateIDOrKey string) (*wftypes.TenantLogicTemplate, error)
	ForkPlatformWorkflowToTenant(ctx context.Context, platformTemplateID string) (*wftypes.TenantWorkflowTemplate, error)
	ResetCompanyLogicToInherited(ctx context.Context, logicKey string) error
	CreateWorkflowFromTemplate(ctx context.Context, templateKey, name string, enabled bool) (*wftypes.Workflow, error)
}

// TemplateRepository exposes direct template reads for handlers that bypass service helpers.
type TemplateRepository interface {
	GetPlatformLogicTemplate(ctx context.Context, id string) (*wftypes.PlatformLogicTemplate, error)
	GetPlatformWorkflowTemplate(ctx context.Context, id string) (*wftypes.PlatformWorkflowTemplate, error)
}

// TemplateHTTPDeps bundles callbacks from the workflow handler layer.
type TemplateHTTPDeps struct {
	Svc                 TemplateService
	Repo                TemplateRepository
	CheckPlatformRead   func(context.Context) error
	VerifyTenant        func(*http.Request) error
	Guard               func(*http.Request, string) error
	CheckLogicView      func(context.Context) error
	CheckLogicEdit      func(context.Context) error
	CheckPermissionEdit func(context.Context) error
	// CheckTenantTemplateWrite allows a write to the tenant's own template
	// tier (fork to tenant). Every company of the tenant that has not made
	// its own version of a rule runs the tenant's, so the write is a tenant
	// administrator's, not a company's.
	CheckTenantTemplateWrite func(context.Context) error
	RespondErr               func(http.ResponseWriter, *http.Request, error)
	DecodeJSON               func(*http.Request, any) error
	GetLogicBundle           func(context.Context, string) (any, error)
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error
}

// TemplateHTTP serves three-tier template HTTP endpoints.
type TemplateHTTP struct {
	deps TemplateHTTPDeps
}

func NewTemplateHTTP(deps TemplateHTTPDeps) *TemplateHTTP {
	return &TemplateHTTP{deps: deps}
}

// Resources a template endpoint can report as missing.
const (
	resourceLogicTemplate    = "platform logic template"
	resourceWorkflowTemplate = "platform workflow template"
	resourceTemplateRevision = "template revision"
	resourceStarterTemplate  = "workflow template"
	resourceRule             = "logic rule"
)

// fail answers a failed request through the module's error mapper. A bare
// repository not-found is reported as a 404 naming the resource the endpoint
// serves; typed errors keep their own status and message.
func (h *TemplateHTTP) fail(w http.ResponseWriter, r *http.Request, err error, resource string) {
	if h.deps.ErrNotFound != nil && errors.Is(err, h.deps.ErrNotFound) {
		err = apperr.NotFoundMsg(resource + " not found")
	}
	h.deps.RespondErr(w, r, err)
}

func (h *TemplateHTTP) allowTemplate(w http.ResponseWriter, r *http.Request, allow func(context.Context) error) bool {
	if !platformhttp.ContinueOrRespond(w, r, h.deps.VerifyTenant(r)) {
		return false
	}
	if allow == nil {
		return true
	}
	return platformhttp.ContinueOrRespond(w, r, allow(r.Context()))
}

func (h *TemplateHTTP) allowTemplateAction(w http.ResponseWriter, r *http.Request, action string) bool {
	if !h.allowTemplate(w, r, nil) {
		return false
	}
	return platformhttp.ContinueOrRespond(w, r, h.deps.Guard(r, action))
}

func (h *TemplateHTTP) ListPlatformLogicTemplates(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	items, err := h.deps.Svc.ListPlatformLogicTemplates(templateListContext(r))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"templates": items})
}

func (h *TemplateHTTP) CreatePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req workflowservice.UpsertPlatformLogicTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.CreatePlatformLogicTemplate(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, t)
}

func (h *TemplateHTTP) GetPlatformLogicTemplateByID(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Repo.GetPlatformLogicTemplate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) UpdatePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req workflowservice.UpsertPlatformLogicTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.UpdatePlatformLogicTemplate(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) DeletePlatformLogicTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.deps.Svc.DeletePlatformLogicTemplate(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err, resourceLogicTemplate)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *TemplateHTTP) ListPlatformWorkflowTemplates(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	items, err := h.deps.Svc.ListPlatformWorkflowTemplates(templateListContext(r))
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"templates": items})
}

func (h *TemplateHTTP) CreatePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req workflowservice.UpsertPlatformWorkflowTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.CreatePlatformWorkflowTemplate(r.Context(), req)
	if err != nil {
		h.deps.RespondErr(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusCreated, t)
}

func (h *TemplateHTTP) GetPlatformWorkflowTemplateByID(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPlatformRead(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Repo.GetPlatformWorkflowTemplate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) UpdatePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	var req workflowservice.UpsertPlatformWorkflowTemplateRequest
	if err := h.deps.DecodeJSON(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	t, err := h.deps.Svc.UpdatePlatformWorkflowTemplate(r.Context(), chi.URLParam(r, "id"), req)
	if err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, t)
}

func (h *TemplateHTTP) DeletePlatformWorkflowTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.CheckPermissionEdit(r.Context()); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := h.deps.Svc.DeletePlatformWorkflowTemplate(r.Context(), chi.URLParam(r, "id")); err != nil {
		h.fail(w, r, err, resourceWorkflowTemplate)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
