package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubTemplateService struct{}

func (stubTemplateService) ListPlatformLogicTemplates(_ context.Context) ([]wftypes.PlatformLogicTemplate, error) {
	return []wftypes.PlatformLogicTemplate{{ID: "tpl-1"}}, nil
}
func (stubTemplateService) CreatePlatformLogicTemplate(_ context.Context, _ workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	return nil, nil
}
func (stubTemplateService) UpdatePlatformLogicTemplate(_ context.Context, _ string, _ workflowservice.UpsertPlatformLogicTemplateRequest) (*wftypes.PlatformLogicTemplate, error) {
	return nil, nil
}
func (stubTemplateService) SubmitPlatformLogicTemplate(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) ApprovePlatformLogicTemplateRevision(_ context.Context, _, _ string) (*wftypes.PlatformLogicTemplate, error) {
	return nil, nil
}
func (stubTemplateService) RejectPlatformLogicTemplateRevision(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) ListPlatformLogicTemplateRevisions(_ context.Context, _ string) ([]coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) RequestPlatformLogicTemplateLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) DeletePlatformLogicTemplate(_ context.Context, _ string) error { return nil }
func (stubTemplateService) ListPlatformWorkflowTemplates(_ context.Context) ([]wftypes.PlatformWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) CreatePlatformWorkflowTemplate(_ context.Context, _ workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) UpdatePlatformWorkflowTemplate(_ context.Context, _ string, _ workflowservice.UpsertPlatformWorkflowTemplateRequest) (*wftypes.PlatformWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) SubmitPlatformWorkflowTemplate(_ context.Context, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) ApprovePlatformWorkflowTemplateRevision(_ context.Context, _, _ string) (*wftypes.PlatformWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) RejectPlatformWorkflowTemplateRevision(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) ListPlatformWorkflowTemplateRevisions(_ context.Context, _ string) ([]coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) RequestPlatformWorkflowTemplateLiveRestore(_ context.Context, _, _, _ string) (*coderevision.Revision, error) {
	return nil, nil
}
func (stubTemplateService) DeletePlatformWorkflowTemplate(_ context.Context, _ string) error {
	return nil
}
func (stubTemplateService) ListTenantLogicTemplateRecords(_ context.Context) ([]wftypes.TenantLogicTemplate, error) {
	return nil, nil
}
func (stubTemplateService) ListTenantWorkflowTemplateRecords(_ context.Context) ([]wftypes.TenantWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) ListWorkflowTemplates(_ context.Context) ([]wftypes.WorkflowStarterTemplate, error) {
	return nil, nil
}
func (stubTemplateService) ForkPlatformLogicToTenant(_ context.Context, _ string) (*wftypes.TenantLogicTemplate, error) {
	return nil, nil
}
func (stubTemplateService) ForkPlatformWorkflowToTenant(_ context.Context, _ string) (*wftypes.TenantWorkflowTemplate, error) {
	return nil, nil
}
func (stubTemplateService) ResetCompanyLogicToInherited(_ context.Context, _ string) error {
	return nil
}
func (stubTemplateService) CreateWorkflowFromTemplate(_ context.Context, _, _ string, _ bool) (*wftypes.Workflow, error) {
	return nil, nil
}

var _ TemplateService = stubTemplateService{}

func TestMountCore_logicRoutes(t *testing.T) {
	r := chi.NewRouter()
	MountCore(r, stubCoreRoutes{})

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/logic/catalog", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("expected logic catalog route at /{tenantId}/logic/catalog")
	}
}

func TestMountCore_canvasRoutes(t *testing.T) {
	r := chi.NewRouter()
	MountCore(r, stubCoreRoutes{})

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/canvas/documents", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("expected canvas documents route at /{tenantId}/canvas/documents")
	}
}

func TestMountTemplates_route(t *testing.T) {
	r := chi.NewRouter()
	tpl := NewTemplateHTTP(TemplateHTTPDeps{
		Svc:               stubTemplateService{},
		CheckPlatformRead: func(context.Context) error { return nil },
		RespondErr:        platformhttp.RespondError,
		DecodeJSON:        platformhttp.DecodeJSON,
	})
	MountTemplates(r, tpl)

	req := httptest.NewRequest(http.MethodGet, "/platform/logic/templates", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("expected platform logic templates route")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestResetCompanyLogic_reportsInheritedDefaultWithoutStoredBundle(t *testing.T) {
	tpl := NewTemplateHTTP(TemplateHTTPDeps{
		Svc:            stubTemplateService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
		GetLogicBundle: func(context.Context, string) (any, error) {
			return nil, apperr.NotFoundMsg("workflow record not found")
		},
	})
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/reset", tpl.ResetCompanyLogic)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/pos.return.policy/reset", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"inherited":true`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// removingTemplateService is stubTemplateService that can also un-pin a rule.
type removingTemplateService struct {
	stubTemplateService
	removed *[]string
}

func (s removingTemplateService) RemoveTenantLogicDefault(_ context.Context, logicKey string) error {
	*s.removed = append(*s.removed, logicKey)
	return nil
}

// ?tier=tenant aims the reset at the workspace's own default: it takes the
// tenant-template write check, never the company's edit permission alone.
func TestResetLogic_tenantTierRemovesTheWorkspaceDefaultForATenantAdminOnly(t *testing.T) {
	var removed []string
	router := func(tenantWrite func(context.Context) error) http.Handler {
		tpl := NewTemplateHTTP(TemplateHTTPDeps{
			Svc:                      removingTemplateService{removed: &removed},
			VerifyTenant:             func(*http.Request) error { return nil },
			CheckLogicEdit:           func(context.Context) error { return nil },
			CheckTenantTemplateWrite: tenantWrite,
			RespondErr:               platformhttp.RespondError,
			DecodeJSON:               platformhttp.DecodeJSON,
		})
		r := chi.NewRouter()
		r.Post("/tenants/{tenantId}/logic/{logicKey}/reset", tpl.ResetCompanyLogic)
		return r
	}
	post := func(h http.Handler) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/pos.return.policy/reset?tier=tenant", nil))
		return rec
	}

	if rec := post(router(func(context.Context) error { return apperr.Forbidden("tenant administrators only") })); rec.Code != http.StatusForbidden || len(removed) != 0 {
		t.Fatalf("a company editor must be refused: status=%d removed=%v", rec.Code, removed)
	}
	if rec := post(router(nil)); rec.Code != http.StatusForbidden || len(removed) != 0 {
		t.Fatalf("a handler wired without the check must refuse: status=%d removed=%v", rec.Code, removed)
	}
	rec := post(router(func(context.Context) error { return nil }))
	if rec.Code != http.StatusOK || len(removed) != 1 || removed[0] != "pos.return.policy" || !strings.Contains(rec.Body.String(), `"tenantDefault":false`) {
		t.Fatalf("a tenant administrator removes the workspace default: status=%d removed=%v body=%s", rec.Code, removed, rec.Body.String())
	}
}
