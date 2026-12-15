package templates

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errTestNotFound = errors.New("workflow: not found")

func testPricingResolveEntry() *CatalogEntry {
	return &CatalogEntry{
		Key:            "pricing.resolve",
		Title:          "Pricing resolve",
		Representation: "graph",
	}
}

func testCatalogHooks(extra map[string]*CatalogEntry) Hooks {
	return Hooks{
		CatalogEntryByKey: func(logicKey string) *CatalogEntry {
			if extra != nil {
				if e, ok := extra[logicKey]; ok {
					return e
				}
			}
			switch logicKey {
			case "pricing.resolve":
				return testPricingResolveEntry()
			case "promotions.stack_policy":
				return &CatalogEntry{Key: logicKey, Title: "Promotion stack policy", Representation: "table"}
			case "sales.discount_approval":
				return &CatalogEntry{Key: logicKey, Title: "Discount approval", Representation: "table"}
			default:
				return nil
			}
		},
	}
}

func TestLogicTemplateToBundle(t *testing.T) {
	entry := &CatalogEntry{Key: "sales.discount_approval", Title: "Discount", Representation: "table"}
	tpl := &wftypes.PlatformLogicTemplate{
		LogicKey:       "sales.discount_approval",
		Name:           "Discount",
		Representation: "table",
		TableContent:   []byte(`{"nodes":[],"edges":[]}`),
		Status:         "published",
	}
	b := logicTemplateToBundle(entry, tpl, logicSourcePlatform)
	if b.Source != logicSourcePlatform {
		t.Fatalf("unexpected source %q", b.Source)
	}
	if len(b.Tables) != 1 {
		t.Fatalf("expected synthetic table")
	}
}

type resolverLookupRepo struct {
	Repository
	tableErr, workflowErr, tenantLogicErr, platformLogicErr error
	tenantWorkflowErr, platformWorkflowErr                  error
	platformLogic                                           *wftypes.PlatformLogicTemplate
	tenantWorkflow                                          *wftypes.TenantWorkflowTemplate
	platformWorkflow                                        *wftypes.PlatformWorkflowTemplate
}

func (r resolverLookupRepo) ListDecisionTables(context.Context, string) ([]decisiontable.DecisionTable, error) {
	return nil, r.tableErr
}

func (r resolverLookupRepo) GetLogicWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	return nil, r.workflowErr
}

func (r resolverLookupRepo) GetTenantLogicTemplateByKey(context.Context, string, string, string) (*wftypes.TenantLogicTemplate, error) {
	return nil, r.tenantLogicErr
}

func (r resolverLookupRepo) GetPlatformLogicTemplateByKey(context.Context, string, string) (*wftypes.PlatformLogicTemplate, error) {
	return r.platformLogic, r.platformLogicErr
}

func (r resolverLookupRepo) GetTenantWorkflowTemplateByKey(context.Context, string, string) (*wftypes.TenantWorkflowTemplate, error) {
	return r.tenantWorkflow, r.tenantWorkflowErr
}

func (r resolverLookupRepo) GetPlatformWorkflowTemplateByKey(context.Context, string) (*wftypes.PlatformWorkflowTemplate, error) {
	return r.platformWorkflow, r.platformWorkflowErr
}

func lookupRepoNotFound() resolverLookupRepo {
	return resolverLookupRepo{
		workflowErr: errTestNotFound, tenantLogicErr: errTestNotFound,
		platformLogicErr: errTestNotFound, tenantWorkflowErr: errTestNotFound,
		platformWorkflowErr: errTestNotFound,
	}
}

func TestResolveLogicBundlePropagatesLookupErrors(t *testing.T) {
	lookupFailure := errors.New("template database unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct {
		name   string
		change func(*resolverLookupRepo)
	}{
		{"company tables", func(r *resolverLookupRepo) { r.tableErr = lookupFailure }},
		{"company workflow", func(r *resolverLookupRepo) { r.workflowErr = lookupFailure }},
		{"tenant template", func(r *resolverLookupRepo) { r.tenantLogicErr = lookupFailure }},
		{"platform template", func(r *resolverLookupRepo) { r.platformLogicErr = lookupFailure }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := lookupRepoNotFound()
			tc.change(&repo)
			svc := NewService(repo, nil, nil, testCatalogHooks(nil), errTestNotFound)
			if _, err := svc.ResolveLogicBundle(ctx, "pricing.resolve"); !errors.Is(err, lookupFailure) {
				t.Fatalf("lookup error = %v, want %v", err, lookupFailure)
			}
		})
	}
}

func TestResolveInheritedLogicBundlePropagatesLookupErrors(t *testing.T) {
	lookupFailure := errors.New("template database unavailable")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, field := range []string{"tenant", "platform"} {
		repo := lookupRepoNotFound()
		if field == "tenant" {
			repo.tenantLogicErr = lookupFailure
		} else {
			repo.platformLogicErr = lookupFailure
		}
		svc := NewService(repo, nil, nil, testCatalogHooks(nil), errTestNotFound)
		if _, err := svc.ResolveInheritedLogicBundle(ctx, "pricing.resolve"); !errors.Is(err, lookupFailure) {
			t.Errorf("%s lookup error = %v, want %v", field, err, lookupFailure)
		}
	}
}

func TestResolveWorkflowTemplatePropagatesTenantLookupError(t *testing.T) {
	lookupFailure := errors.New("template database unavailable")
	repo := lookupRepoNotFound()
	repo.tenantWorkflowErr = lookupFailure
	svc := NewService(repo, nil, nil, testCatalogHooks(nil), errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, _, err := svc.ResolveWorkflowTemplate(ctx, "example"); !errors.Is(err, lookupFailure) {
		t.Fatalf("tenant lookup error = %v, want %v", err, lookupFailure)
	}
}

func TestResolveLogicBundleMissingTemplatesRemainNotFound(t *testing.T) {
	svc := NewService(lookupRepoNotFound(), nil, nil, testCatalogHooks(nil), errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.ResolveLogicBundle(ctx, "pricing.resolve"); !errors.Is(err, errTestNotFound) {
		t.Fatalf("missing template error = %v, want not found", err)
	}
}

type revisionFailurePool struct {
	db.Pool
	err error
}

func (p revisionFailurePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, p.err
}

func TestTemplateResolutionPropagatesRevisionReadError(t *testing.T) {
	lookupFailure := errors.New("published revisions unavailable")
	repo := lookupRepoNotFound()
	repo.platformLogicErr = nil
	repo.platformLogic = &wftypes.PlatformLogicTemplate{ID: "logic-template"}
	repo.platformWorkflowErr = nil
	repo.platformWorkflow = &wftypes.PlatformWorkflowTemplate{ID: "workflow-template"}
	revs := coderevision.NewStore(revisionFailurePool{err: lookupFailure}, nil)
	svc := NewService(repo, revs, nil, testCatalogHooks(nil), errTestNotFound)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	if _, err := svc.ResolveLogicBundle(ctx, "pricing.resolve"); !errors.Is(err, lookupFailure) {
		t.Fatalf("logic revision read error = %v, want %v", err, lookupFailure)
	}
	if _, _, err := svc.ResolveWorkflowTemplate(ctx, "example"); !errors.Is(err, lookupFailure) {
		t.Fatalf("workflow revision read error = %v, want %v", err, lookupFailure)
	}
}
