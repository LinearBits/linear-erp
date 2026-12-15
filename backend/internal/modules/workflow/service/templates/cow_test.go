package templates

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestResetCompanyLogicToInherited_UnknownKey(t *testing.T) {
	svc := NewService(nil, nil, nil, testCatalogHooks(nil), errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
	})
	err := svc.ResetCompanyLogicToInherited(ctx, "not.a.real.key")
	if !errors.Is(err, errTestNotFound) {
		t.Fatalf("expected errTestNotFound, got %v", err)
	}
}

type cowLineageRepo struct {
	Repository
	template      *wftypes.TenantLogicTemplate
	lineageErr    error
	createdTables int
	createdGraphs int
	platformIDErr error
	platformByKey int
}

func (r *cowLineageRepo) HasCompanyLogicOverride(context.Context, string) (bool, error) {
	return false, nil
}

func (r *cowLineageRepo) ListDecisionTables(context.Context, string) ([]decisiontable.DecisionTable, error) {
	return nil, nil
}

func (r *cowLineageRepo) GetLogicWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	return nil, errTestNotFound
}

func (r *cowLineageRepo) GetTenantLogicTemplateByKey(context.Context, string, string, string) (*wftypes.TenantLogicTemplate, error) {
	return r.template, nil
}

func (r *cowLineageRepo) CreateDecisionTable(context.Context, *decisiontable.DecisionTable) error {
	r.createdTables++
	return nil
}

func (r *cowLineageRepo) SetDecisionTableLineage(context.Context, string, string, string, int, time.Time) error {
	return r.lineageErr
}

func (r *cowLineageRepo) UpsertLogicWorkflow(context.Context, string, wftypes.WorkflowGraph, string) (*wftypes.Workflow, error) {
	r.createdGraphs++
	return &wftypes.Workflow{ID: "wf-1"}, nil
}

func (r *cowLineageRepo) SetLogicWorkflowLineage(context.Context, string, wftypes.TemplateProvenance, string) error {
	return r.lineageErr
}

func (r *cowLineageRepo) GetPlatformLogicTemplate(context.Context, string) (*wftypes.PlatformLogicTemplate, error) {
	return nil, r.platformIDErr
}

func (r *cowLineageRepo) GetPlatformLogicTemplateByKey(context.Context, string, string) (*wftypes.PlatformLogicTemplate, error) {
	r.platformByKey++
	return nil, errTestNotFound
}

func TestEnsureCompanyLogicOverrideRequiresLineage(t *testing.T) {
	lineageFailure := errors.New("lineage write failed")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name, content          string
		wantTables, wantGraphs int
	}{
		{"table", `{"nodes":[],"edges":[]}`, 1, 0},
		{"graph", `{"nodes":[{"id":"n1","type":"logic-output"}],"edges":[]}`, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl := &wftypes.TenantLogicTemplate{PlatformLogicTemplate: wftypes.PlatformLogicTemplate{ID: "tpl-1", LogicKey: "pricing.resolve"}}
			if tc.name == "table" {
				tpl.TableContent = []byte(tc.content)
			} else {
				tpl.GraphData = []byte(tc.content)
			}
			repo := &cowLineageRepo{template: tpl, lineageErr: lineageFailure}
			// The copy takes the rule's lock through the revision store, so the
			// store needs a pool that accepts the statement.
			revs := coderevision.NewStore(&revisionTable{}, testutil.NoOpTxManager{})
			svc := NewService(repo, revs, nil, testCatalogHooks(nil), errTestNotFound)
			if err := svc.EnsureCompanyLogicOverride(ctx, "pricing.resolve"); !errors.Is(err, lineageFailure) {
				t.Fatalf("lineage error = %v, want %v", err, lineageFailure)
			}
			if repo.createdTables != tc.wantTables || repo.createdGraphs != tc.wantGraphs {
				t.Fatalf("writes before lineage failure: tables=%d graphs=%d", repo.createdTables, repo.createdGraphs)
			}
		})
	}
}

func TestForkPlatformLogicToTenantFallsBackOnlyOnNotFound(t *testing.T) {
	lookupFailure := errors.New("platform template lookup failed")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	repo := &cowLineageRepo{platformIDErr: lookupFailure}
	svc := NewService(repo, nil, nil, testCatalogHooks(nil), errTestNotFound)
	if _, err := svc.ForkPlatformLogicToTenant(ctx, "template-key"); !errors.Is(err, lookupFailure) || repo.platformByKey != 0 {
		t.Fatalf("database error fell through to key lookup: err=%v calls=%d", err, repo.platformByKey)
	}
	repo.platformIDErr = errTestNotFound
	if _, err := svc.ForkPlatformLogicToTenant(ctx, "template-key"); !errors.Is(err, errTestNotFound) || repo.platformByKey != 1 {
		t.Fatalf("missing id did not try key lookup: err=%v calls=%d", err, repo.platformByKey)
	}
}

// forkRepo serves one platform template of each kind by id and records what a
// fork stores for the tenant.
type forkRepo struct {
	Repository
	storedLogic    int
	storedWorkflow int
}

func (r *forkRepo) GetPlatformLogicTemplate(context.Context, string) (*wftypes.PlatformLogicTemplate, error) {
	return &wftypes.PlatformLogicTemplate{ID: "logic-template", LogicKey: "pricing.resolve"}, nil
}

func (r *forkRepo) GetPlatformWorkflowTemplate(context.Context, string) (*wftypes.PlatformWorkflowTemplate, error) {
	return &wftypes.PlatformWorkflowTemplate{ID: "workflow-template", TemplateKey: "example"}, nil
}

func (r *forkRepo) UpsertTenantLogicTemplate(context.Context, *wftypes.TenantLogicTemplate) error {
	r.storedLogic++
	return nil
}

func (r *forkRepo) UpsertTenantWorkflowTemplate(context.Context, *wftypes.TenantWorkflowTemplate) error {
	r.storedWorkflow++
	return nil
}

// A fork gives the tenant what tenants run: the published revision laid over
// the row, which may hold an edit still waiting for approval. A fork that
// cannot read the published revision stores nothing.
func TestForksReadThePublishedRevisionOfThePlatformTemplate(t *testing.T) {
	lookupFailure := errors.New("published revisions unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	repo := &forkRepo{}
	revs := coderevision.NewStore(revisionFailurePool{err: lookupFailure}, nil)
	svc := NewService(repo, revs, nil, testCatalogHooks(nil), errTestNotFound)
	if _, err := svc.ForkPlatformLogicToTenant(ctx, "logic-template"); !errors.Is(err, lookupFailure) || repo.storedLogic != 0 {
		t.Fatalf("logic fork did not read the published revision: err=%v stored=%d", err, repo.storedLogic)
	}
	if _, err := svc.ForkPlatformWorkflowToTenant(ctx, "workflow-template"); !errors.Is(err, lookupFailure) || repo.storedWorkflow != 0 {
		t.Fatalf("workflow fork did not read the published revision: err=%v stored=%d", err, repo.storedWorkflow)
	}
}

func TestCreateWorkflowFromTemplatePassesInitialStateToCreate(t *testing.T) {
	repo := lookupRepoNotFound()
	repo.tenantWorkflowErr = nil
	repo.tenantWorkflow = &wftypes.TenantWorkflowTemplate{
		PlatformWorkflowTemplate: wftypes.PlatformWorkflowTemplate{
			ID: "tenant-template-1", TemplateKey: "starter-key", Name: "Starter", Trigger: "manual",
			Data: []byte(`{"nodes":[],"edges":[]}`), Version: 3,
		},
		TenantID: "t1", SourcePlatformTemplateID: "platform-template-1",
	}
	var created CreateWorkflowRequest
	hooks := testCatalogHooks(nil)
	hooks.CreateWorkflow = func(_ context.Context, req CreateWorkflowRequest) (*wftypes.Workflow, error) {
		created = req
		return &wftypes.Workflow{ID: "wf-1", Enabled: req.Enabled}, nil
	}
	svc := NewService(repo, nil, nil, hooks, errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	wf, err := svc.CreateWorkflowFromTemplate(ctx, "starter-key", "Custom", false)
	if err != nil {
		t.Fatal(err)
	}
	if wf.Enabled || created.Enabled || created.Name != "Custom" || created.TemplateKey != "starter-key" || created.Provenance == nil ||
		created.Provenance.TenantTemplateID != "tenant-template-1" || created.Provenance.PlatformTemplateID != "platform-template-1" || created.Provenance.SourceVersion != 3 {
		t.Fatalf("template create input lost state or lineage: workflow=%+v request=%+v", wf, created)
	}
}

// An approval chain starter asked for on the workflow create endpoint is the
// caller's mistake, answered 422, not a server error.
func TestCreateWorkflowFromAnApprovalStarterIsAValidationError(t *testing.T) {
	repo := lookupRepoNotFound()
	repo.tenantWorkflowErr = nil
	repo.tenantWorkflow = &wftypes.TenantWorkflowTemplate{
		PlatformWorkflowTemplate: wftypes.PlatformWorkflowTemplate{
			ID: "tenant-template-1", TemplateKey: "approval-key", Name: "Approvals", Category: "approval",
			Data: []byte(`{"kind":"approval","steps":[]}`),
		},
		TenantID: "t1",
	}
	svc := NewService(repo, nil, nil, testCatalogHooks(nil), errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := svc.CreateWorkflowFromTemplate(ctx, "approval-key", "", false)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %v", err)
	}
}
