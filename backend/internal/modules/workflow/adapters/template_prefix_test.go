package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errBareNotFound = errors.New("workflow: not found")

// recordingTemplateService records what the tenant template handlers pass on
// and answers with err.
type recordingTemplateService struct {
	stubTemplateService
	err          error
	forkedLogic  string
	forkedFlow   string
	fromTemplate struct {
		key     string
		enabled bool
		called  bool
	}
}

func (s *recordingTemplateService) ForkPlatformLogicToTenant(_ context.Context, id string) (*wftypes.TenantLogicTemplate, error) {
	s.forkedLogic = id
	return &wftypes.TenantLogicTemplate{}, s.err
}

func (s *recordingTemplateService) ForkPlatformWorkflowToTenant(_ context.Context, id string) (*wftypes.TenantWorkflowTemplate, error) {
	s.forkedFlow = id
	return &wftypes.TenantWorkflowTemplate{}, s.err
}

func (s *recordingTemplateService) CreateWorkflowFromTemplate(_ context.Context, key, _ string, enabled bool) (*wftypes.Workflow, error) {
	s.fromTemplate.key, s.fromTemplate.enabled, s.fromTemplate.called = key, enabled, true
	return &wftypes.Workflow{ID: "wf-new", Enabled: enabled}, s.err
}

func (s *recordingTemplateService) DeletePlatformWorkflowTemplate(context.Context, string) error {
	return s.err
}

type missingTemplateRepo struct{ err error }

func (m missingTemplateRepo) GetPlatformLogicTemplate(context.Context, string) (*wftypes.PlatformLogicTemplate, error) {
	return nil, m.err
}

func (m missingTemplateRepo) GetPlatformWorkflowTemplate(context.Context, string) (*wftypes.PlatformWorkflowTemplate, error) {
	return nil, m.err
}

func templateRouter(svc TemplateService, repoErr error) http.Handler {
	allow := func(context.Context) error { return nil }
	r := chi.NewRouter()
	MountTemplates(r, NewTemplateHTTP(TemplateHTTPDeps{
		Svc:                      svc,
		Repo:                     missingTemplateRepo{err: repoErr},
		CheckPlatformRead:        allow,
		VerifyTenant:             func(*http.Request) error { return nil },
		Guard:                    func(*http.Request, string) error { return nil },
		CheckLogicView:           allow,
		CheckLogicEdit:           allow,
		CheckPermissionEdit:      allow,
		CheckTenantTemplateWrite: allow,
		RespondErr:               platformhttp.RespondError,
		DecodeJSON:               platformhttp.DecodeJSON,
		ErrNotFound:              errBareNotFound,
	}))
	return r
}

func serveTemplate(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The gallery lists starters under prefixed ids; a fork addresses the
// template by its own id, with or without the prefix.
func TestForkTemplate_AcceptsGalleryAndPlainIDs(t *testing.T) {
	svc := &recordingTemplateService{}
	h := templateRouter(svc, nil)

	for path, want := range map[string]string{
		"/tenants/t1/logic/templates/platform:abc/fork-tenant": "abc",
		"/tenants/t1/logic/templates/plain/fork-tenant":        "plain",
	} {
		if rec := serveTemplate(h, http.MethodPost, path, ""); rec.Code != http.StatusCreated || svc.forkedLogic != want {
			t.Fatalf("%s: status=%d forked=%q, want %q", path, rec.Code, svc.forkedLogic, want)
		}
	}
	for path, want := range map[string]string{
		"/tenants/t1/workflow/templates/platform-wf:abc/fork-tenant": "abc",
		"/tenants/t1/workflow/templates/plain/fork-tenant":           "plain",
	} {
		if rec := serveTemplate(h, http.MethodPost, path, ""); rec.Code != http.StatusCreated || svc.forkedFlow != want {
			t.Fatalf("%s: status=%d forked=%q, want %q", path, rec.Code, svc.forkedFlow, want)
		}
	}
}

// The workflow starter lists belong to workflows: a role that may view
// workflows but not business logic (supervisor, the warehouse manager) reads
// them, and the logic template list stays with the logic permission.
func TestWorkflowStarterListsFollowTheWorkflowPermission(t *testing.T) {
	denied := func(context.Context) error { return apperr.Forbidden("no logic access") }
	allow := func(context.Context) error { return nil }
	var asked []string
	r := chi.NewRouter()
	MountTemplates(r, NewTemplateHTTP(TemplateHTTPDeps{
		Svc:               stubTemplateService{},
		CheckPlatformRead: allow,
		VerifyTenant:      func(*http.Request) error { return nil },
		Guard: func(_ *http.Request, action string) error {
			asked = append(asked, action)
			return nil
		},
		CheckLogicView:      denied,
		CheckLogicEdit:      denied,
		CheckPermissionEdit: denied,
		RespondErr:          platformhttp.RespondError,
		DecodeJSON:          platformhttp.DecodeJSON,
	}))

	for _, path := range []string{"/tenants/t1/workflow/templates", "/tenants/t1/workflow/tenant-templates"} {
		if rec := serveTemplate(r, http.MethodGet, path, ""); rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s, want 200 for a workflow viewer", path, rec.Code, rec.Body.String())
		}
	}
	if len(asked) != 2 || asked[0] != "view" || asked[1] != "view" {
		t.Fatalf("the starter lists must ask for workflow:view, asked %v", asked)
	}
	if rec := serveTemplate(r, http.MethodGet, "/tenants/t1/logic/tenant-templates", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("the logic template list keeps the logic permission, got %d", rec.Code)
	}
}

// A workflow made from a template is created disabled unless the request
// switches it on, like every other new workflow.
func TestCreateWorkflowFromTemplate_IsDisabledUnlessAsked(t *testing.T) {
	for body, want := range map[string]bool{
		`{"templateKey":"erp-low-stock-alert"}`:                 false,
		`{"templateKey":"erp-low-stock-alert","enabled":false}`: false,
		`{"templateKey":"erp-low-stock-alert","enabled":true}`:  true,
	} {
		svc := &recordingTemplateService{}
		rec := serveTemplate(templateRouter(svc, nil), http.MethodPost, "/tenants/t1/workflows/from-template", body)
		if rec.Code != http.StatusCreated || !svc.fromTemplate.called || svc.fromTemplate.enabled != want {
			t.Fatalf("%s: status=%d enabled=%v, want %v", body, rec.Code, svc.fromTemplate.enabled, want)
		}
	}
}

// The template admin routes used to answer every missing record with
// "workflow not found"; they now say which resource is missing and pass a
// typed error through unchanged.
func TestTemplateHandlers_NameTheMissingResource(t *testing.T) {
	missing := templateRouter(&recordingTemplateService{err: errBareNotFound}, errBareNotFound)
	tests := []struct {
		method, path, body, want string
	}{
		{http.MethodGet, "/platform/logic/templates/tpl-1", "", "platform logic template not found"},
		{http.MethodGet, "/platform/workflow/templates/tpl-1", "", "platform workflow template not found"},
		{http.MethodDelete, "/platform/workflow/templates/tpl-1", "", "platform workflow template not found"},
		{http.MethodPost, "/tenants/t1/workflows/from-template", `{"templateKey":"gone"}`, "workflow template not found"},
	}
	for _, tc := range tests {
		rec := serveTemplate(missing, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s: status=%d body=%s, want 404 %q", tc.method, tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}

	typed := templateRouter(&recordingTemplateService{err: apperr.NotFoundMsg("code revision not found")}, nil)
	rec := serveTemplate(typed, http.MethodDelete, "/platform/workflow/templates/tpl-1", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "code revision not found") {
		t.Fatalf("a typed not-found must keep its message: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// A fork writes the tenant's own template tier, which every company of the
// tenant inherits: the right to edit one company's rules is not enough, and a
// handler wired without the tenant-level check refuses.
func TestForkTemplate_NeedsTheTenantLevelCheck(t *testing.T) {
	allow := func(context.Context) error { return nil }
	for name, check := range map[string]func(context.Context) error{
		"company administrator": func(context.Context) error { return apperr.Forbidden("tenant administrators only") },
		"check not wired":       nil,
	} {
		svc := &recordingTemplateService{}
		r := chi.NewRouter()
		MountTemplates(r, NewTemplateHTTP(TemplateHTTPDeps{
			Svc:                      svc,
			VerifyTenant:             func(*http.Request) error { return nil },
			Guard:                    func(*http.Request, string) error { return nil },
			CheckLogicView:           allow,
			CheckLogicEdit:           allow,
			CheckPermissionEdit:      allow,
			CheckTenantTemplateWrite: check,
			RespondErr:               platformhttp.RespondError,
			DecodeJSON:               platformhttp.DecodeJSON,
		}))
		for _, path := range []string{"/tenants/t1/logic/templates/abc/fork-tenant", "/tenants/t1/workflow/templates/abc/fork-tenant"} {
			if rec := serveTemplate(r, http.MethodPost, path, ""); rec.Code != http.StatusForbidden {
				t.Fatalf("%s, %s: status=%d, want 403", name, path, rec.Code)
			}
		}
		if svc.forkedLogic != "" || svc.forkedFlow != "" {
			t.Fatalf("%s: a template was forked", name)
		}
	}
}
