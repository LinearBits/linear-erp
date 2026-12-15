//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	billinghttp "github.com/LinearBits/linear-erp/internal/modules/billing/handlers/http"
	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	billingservice "github.com/LinearBits/linear-erp/internal/modules/billing/service"
	edgefunctionsservice "github.com/LinearBits/linear-erp/internal/modules/edge_functions/service"
	edgefunctionstypes "github.com/LinearBits/linear-erp/internal/modules/edge_functions/types"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	obsservice "github.com/LinearBits/linear-erp/internal/modules/observability/service"
	promotionsservice "github.com/LinearBits/linear-erp/internal/modules/promotions/service"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestPromotionsHTTPFlow drives the promotion lifecycle functions against
// persisted rows: each transition reads the stored status, re-validates the
// record when it becomes active, and persists the result.
func TestPromotionsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(db)})
	// Lifecycle actions persist through the registered Promotion CRUD service.
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.Register("Promotion", promotionsservice.NewCRUDService(deps))
	handler := residualFunctionHandler(t, tenantID, companyID, "promotions", entityRepo, func(reg *functions.Registry) {
		promotionsservice.RegisterFunctions(reg, promotionsservice.New(deps))
	})
	insert := func(name string, discount float64) string {
		id := uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO promotions (id, tenant_id, company_id, name, status, promotion_type, discount_value, applies_to)
			VALUES ($1, $2, $3, $4, 'draft', 'percentage', $5, 'all')`, id, tenantID, companyID, name, discount); err != nil {
			t.Fatalf("insert promotion: %v", err)
		}
		t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM promotions WHERE id = $1`, id) })
		return id
	}
	call := func(fn, id string) *httptest.ResponseRecorder {
		return doFunctionPostIT(t, handler, "/"+fn, map[string]any{"id": id})
	}
	stored := func(id string) string {
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM promotions WHERE id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status
	}

	id := insert("Flow Promo", 10)
	for _, step := range []struct{ fn, want string }{
		{"launchPromotion", "active"},
		{"pausePromotion", "paused"},
		{"resumePromotion", "active"},
		{"expirePromotion", "expired"},
	} {
		decodeFunctionData(t, call(step.fn, id), step.fn)
		if got := stored(id); got != step.want {
			t.Fatalf("%s: stored status %q, want %q", step.fn, got, step.want)
		}
	}
	assertFlowHTTPFailure(t, call("cancelPromotion", id), "cancelPromotion")
	assertFlowHTTPFailure(t, call("launchPromotion", id), "launchPromotion")

	broken := insert("Zero Percent", 0)
	assertFlowHTTPFailure(t, call("launchPromotion", broken), "launchPromotion")
	if got := stored(broken); got != "draft" {
		t.Fatalf("incomplete promotion must stay draft, got %q", got)
	}
	decodeFunctionData(t, call("cancelPromotion", broken), "cancelPromotion")
	if got := stored(broken); got != "cancelled" {
		t.Fatalf("cancel: stored status %q", got)
	}
}

func TestBillingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("get subscription returns none envelope", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		routes := billinghttp.NewRoutes(billingservice.NewService(billingrepo.NewRepository(db), nil), "", permissiveIntegrationAuthPort{})

		r := chi.NewRouter()
		r.Get("/billing/subscription", routes.HandleGetSubscription)
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-billing", "tenant_admin")(r)

		req := httptest.NewRequest(http.MethodGet, "/billing/subscription", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get subscription status=%d body=%s", rec.Code, rec.Body.String())
		}
		// No subscription yet: an empty success.
		if strings.Contains(rec.Body.String(), `"error"`) {
			t.Fatalf("unexpected body %s", rec.Body.String())
		}
	})

	t.Run("get subscription rejects unauthorized", func(t *testing.T) {
		db, _, cancel := openFlowIntegrationDB(t)
		defer cancel()
		routes := billinghttp.NewRoutes(billingservice.NewService(billingrepo.NewRepository(db), nil), "", denyingAuthPort{})
		req := httptest.NewRequest(http.MethodGet, "/billing/subscription", nil)
		rec := httptest.NewRecorder()
		routes.HandleGetSubscription(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("expected auth failure, got 200 body=%s", rec.Body.String())
		}
	})
}

type denyingAuthPort struct{}

func (denyingAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: false, Reason: "denied"}
}
func (denyingAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return apperr.Unauthorized("denied")
}
func (denyingAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, apperr.Unauthorized("denied")
}
func (denyingAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}
func (denyingAuthPort) PassesDataScope(_ context.Context, _ string, _ map[string]any) bool {
	return false
}
func (denyingAuthPort) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (denyingAuthPort) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (denyingAuthPort) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func TestReportsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("getTrialBalance returns data envelope", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		// Reports read the ledger through finance's own lookup capability,
		// not the CRUD stand-in the shared integration registry carries.
		reg := pluginkit.NewServiceRegistry()
		reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
		deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, TxMgr: typedrepo.NewTxManager(db)})
		financeRepo := finrepo.NewRepository(db)
		deps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(
			financeservice.NewService(deps, financeRepo), financeRepo, crudPort, nil))
		handler := residualFunctionHandler(t, tenantID, companyID, "reports", entityRepo, func(reg *functions.Registry) {
			reportsservice.RegisterFunctions(reg, reportsservice.NewService(deps))
		})
		rec := doFunctionPostIT(t, handler, "/getTrialBalance", map[string]any{})
		if rec.Code != http.StatusOK {
			t.Fatalf("getTrialBalance status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("getTrialBalance rejects invalid JSON", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		handler := residualFunctionHandler(t, tenantID, companyID, "reports", entityRepo, func(reg *functions.Registry) {
			reportsservice.RegisterFunctions(reg, reportsservice.NewService(deps))
		})
		req := httptest.NewRequest(http.MethodPost, "/getTrialBalance", bytes.NewReader([]byte(`{not-json`)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "getTrialBalance invalid JSON")
	})
}

func TestTemplatesHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("create and list template", func(t *testing.T) {
		runResidualEntityCreateList(t, "template", map[string]any{
			"id":       "c1000013-0013-4013-8013-0000000000t1",
			"name":     "Flow Invoice Template",
			"category": "invoice",
			"content":  "<p>{{document.title}} {{document.number}}</p>",
		})
	})
	t.Run("rejects invalid entity and invalid body", func(t *testing.T) {
		runResidualEntityRejects(t, "template")
	})
}

func TestEdgeFunctionsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("create and list ServerlessFunction then invoke", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		fnID := "c1000013-0013-4013-8013-0000000000e1"
		_, _ = db.Exec(ctx, `DELETE FROM serverless_functions WHERE id = $1`, fnID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		entityH := flowEntityHandler(tenantID, companyID, entityRepo)
		createResp := doEntityPostIT(t, entityH, "/ServerlessFunction/", map[string]any{
			"id":          fnID,
			"name":        "FlowEcho",
			"script_body": "1 + 1",
			"active":      true,
		})
		if createResp.Code != http.StatusCreated && createResp.Code != http.StatusOK {
			t.Fatalf("create ServerlessFunction: expected 201/200, got %d body=%s", createResp.Code, createResp.Body.String())
		}

		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := edgefunctionsservice.NewService(deps)
		handler := residualFunctionHandler(t, tenantID, companyID, "edge", entityRepo, func(reg *functions.Registry) {
			reg.RegisterFunc("edgeFunctionsInvoke", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var req edgefunctionstypes.InvokeFunctionRequest
				if err := json.Unmarshal(payload, &req); err != nil {
					return nil, err
				}
				return svc.InvokeFunction(ctx, req)
			}, functions.WithAllowAll())
		})
		rec := doFunctionPostIT(t, handler, "/edgeFunctionsInvoke", map[string]any{
			"name":    "FlowEcho",
			"payload": map[string]any{},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("edgeFunctionsInvoke status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("edgeFunctionsInvoke rejects empty name", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		entityRepo := repository.NewPostgresEntityRepository(db)
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := edgefunctionsservice.NewService(deps)
		handler := residualFunctionHandler(t, tenantID, companyID, "edge", entityRepo, func(reg *functions.Registry) {
			reg.RegisterFunc("edgeFunctionsInvoke", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var req edgefunctionstypes.InvokeFunctionRequest
				if err := json.Unmarshal(payload, &req); err != nil {
					return nil, err
				}
				return svc.InvokeFunction(ctx, req)
			}, functions.WithAllowAll())
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/edgeFunctionsInvoke", map[string]any{
			"name": "",
		}), "edgeFunctionsInvoke")
	})
}

func TestObservabilityHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("query-performance succeeds for platform_admin", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		_, _ = ensureFlowIntegrationFixtures(ctx, t, db)

		deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, Registry: pluginkit.NewServiceRegistry()})
		deps.Registry.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
		handler := testutil.NewIntegrationScopeMiddleware("", "", "it-obs", "platform_admin")(
			obsservice.NewObservabilityHandler(deps).Routes(),
		)
		req := httptest.NewRequest(http.MethodGet, "/query-performance", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		// Authz must pass for platform_admin. The baseline migration creates
		// pg_stat_statements, but it reads only where the server preloads it
		// (shared_preload_libraries), which neither the documented postgres:18
		// dev database nor a Homebrew one does; the handler then answers 503
		// after the gate, which still proves the operator path is open
		// (tenant_admin is denied in the sibling case).
		if rec.Code == http.StatusForbidden {
			t.Fatalf("expected platform_admin to pass operator gate, got 403 body=%s", rec.Body.String())
		}
		switch {
		case rec.Code == http.StatusOK:
		case rec.Code == http.StatusServiceUnavailable && strings.Contains(rec.Body.String(), "pg_stat_statements"):
			t.Logf("pg_stat_statements is not loaded here; the gate passed: %s", rec.Body.String())
		default:
			t.Fatalf("query-performance status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("query-performance denies tenant_admin", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, Registry: pluginkit.NewServiceRegistry()})
		deps.Registry.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-obs-tenant", "tenant_admin")(
			obsservice.NewObservabilityHandler(deps).Routes(),
		)
		req := httptest.NewRequest(http.MethodGet, "/query-performance", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("expected deny for tenant_admin, got 200")
		}
	})
}
