//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSystemHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("getTenantWorkspacePolicies reads tenant config", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := systemservice.NewService(deps, nil, systemrepo.NewRepository(db))

		registry := functions.NewRegistry()
		systemservice.RegisterFunctions(registry, svc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-sys-user", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{})
		req := httptest.NewRequest(http.MethodPost, "/getTenantWorkspacePolicies", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("getTenantWorkspacePolicies status=%d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data envelope, got %#v", resp)
		}
		if data["mfa_enforcement"] == nil {
			t.Fatalf("expected mfa_enforcement field, got %#v", data)
		}
	})

	t.Run("validateEntityData rejects cross-tenant company id", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := systemservice.NewService(deps, nil, systemrepo.NewRepository(db))

		registry := functions.NewRegistry()
		systemservice.RegisterFunctions(registry, svc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-sys-user", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{
			"entity_name": "Product",
			"data": map[string]any{
				"tenant_id":  tenantID,
				"company_id": testutil.FlowTestCompanyID2,
				"name":       "Cross Tenant Product",
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/validateEntityData", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("expected validateEntityData to fail for cross-tenant company, got 200 body=%s", rec.Body.String())
		}
	})
}
