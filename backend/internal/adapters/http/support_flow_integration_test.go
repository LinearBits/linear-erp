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
	supportservice "github.com/LinearBits/linear-erp/internal/modules/support/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSupportHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("escalate then close support case lifecycle", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedSupportCaseFixture(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		previous := crud.DefaultRegistry()
		crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
		t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
		deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config()})
		crud.RegisterConfiguredEntity(
			crud.EntityConfigWithNormalizers("SupportCase", "support", supportservice.NormalizeSupportCaseCreate, supportservice.NormalizeSupportCaseUpdate),
			deps,
		)
		supportSvc := supportservice.New(deps)

		registry := functions.NewRegistry()
		supportservice.RegisterFunctions(registry, supportSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-support-user", "tenant_admin")(fh.Routes())

		escalateBody, _ := json.Marshal(map[string]any{"id": testutil.SupportCaseID})
		escalateReq := httptest.NewRequest(http.MethodPost, "/escalateSupportCase", bytes.NewReader(escalateBody))
		escalateReq.Header.Set("Content-Type", "application/json")
		escalateRec := httptest.NewRecorder()
		handler.ServeHTTP(escalateRec, escalateReq)
		if escalateRec.Code != http.StatusOK {
			t.Fatalf("escalateSupportCase status=%d body=%s", escalateRec.Code, escalateRec.Body.String())
		}

		var escalateResp map[string]any
		if err := json.Unmarshal(escalateRec.Body.Bytes(), &escalateResp); err != nil {
			t.Fatalf("decode escalate response: %v", err)
		}
		escalated, ok := escalateResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in escalate response, got %#v", escalateResp)
		}
		if escalated["status"] != "pending" {
			t.Fatalf("expected status pending, got %#v", escalated["status"])
		}
		if escalated["priority"] != "high" {
			t.Fatalf("expected priority high, got %#v", escalated["priority"])
		}

		closeBody, _ := json.Marshal(map[string]any{"id": testutil.SupportCaseID, "resolution": "Fixed in integration test"})
		closeReq := httptest.NewRequest(http.MethodPost, "/closeSupportCase", bytes.NewReader(closeBody))
		closeReq.Header.Set("Content-Type", "application/json")
		closeRec := httptest.NewRecorder()
		handler.ServeHTTP(closeRec, closeReq)
		if closeRec.Code != http.StatusOK {
			t.Fatalf("closeSupportCase status=%d body=%s", closeRec.Code, closeRec.Body.String())
		}

		var closeResp map[string]any
		if err := json.Unmarshal(closeRec.Body.Bytes(), &closeResp); err != nil {
			t.Fatalf("decode close response: %v", err)
		}
		closed, ok := closeResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in close response, got %#v", closeResp)
		}
		if closed["status"] != "closed" {
			t.Fatalf("expected status closed, got %#v", closed["status"])
		}
		if closed["resolved_at"] == nil {
			t.Fatal("expected resolved_at to be set")
		}

		var status, resolution string
		var resolved bool
		err = db.QueryRow(ctx, `
			SELECT status, resolution, resolved_at IS NOT NULL
			FROM support_cases WHERE id = $1`, testutil.SupportCaseID).
			Scan(&status, &resolution, &resolved)
		if err != nil {
			t.Fatalf("fetch persisted support case: %v", err)
		}
		if status != "closed" || resolution != "Fixed in integration test" || !resolved {
			t.Fatalf("persisted support case lifecycle = status %q resolution %q resolved %t", status, resolution, resolved)
		}
	})

	t.Run("escalate rejects closed support case", func(t *testing.T) {
		handler, id := lifecycleFlowHandler(t, "support", "SupportCase", map[string]any{
			"subject": "Already closed", "status": "closed",
		}, func(reg *functions.Registry, deps pluginkit.ServiceDeps) {
			supportservice.RegisterFunctions(reg, supportservice.New(deps))
		})
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/escalateSupportCase", map[string]any{"id": id}), "escalateSupportCase")
	})
}
