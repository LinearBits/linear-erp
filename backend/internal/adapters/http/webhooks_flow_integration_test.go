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
	webhooksservice "github.com/LinearBits/linear-erp/internal/modules/webhooks/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestWebhooksHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("registerWebhook succeeds", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := webhooksservice.NewService(deps)

		registry := functions.NewRegistry()
		webhooksservice.RegisterFunctions(registry, svc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-wh-user", "tenant_admin")(fh.Routes())

		regBody, _ := json.Marshal(map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
			"url":        "https://example.com/hooks/flow-integration",
			"events":     []string{"sale.created"},
			"secret":     "flow-webhook-secret",
		})
		regReq := httptest.NewRequest(http.MethodPost, "/registerWebhook", bytes.NewReader(regBody))
		regReq.Header.Set("Content-Type", "application/json")
		regRec := httptest.NewRecorder()
		handler.ServeHTTP(regRec, regReq)
		if regRec.Code != http.StatusOK {
			t.Fatalf("registerWebhook status=%d body=%s", regRec.Code, regRec.Body.String())
		}

		var regResp map[string]any
		if err := json.Unmarshal(regRec.Body.Bytes(), &regResp); err != nil {
			t.Fatalf("decode register response: %v", err)
		}
		data, ok := regResp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in register response, got %#v", regResp)
		}
		if data["url"] != "https://example.com/hooks/flow-integration" {
			t.Fatalf("expected registered url, got %#v", data["url"])
		}
		if data["status"] != "active" {
			t.Fatalf("expected status active, got %#v", data["status"])
		}
	})

	t.Run("registerWebhook rejects invalid url", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		svc := webhooksservice.NewService(deps)

		registry := functions.NewRegistry()
		webhooksservice.RegisterFunctions(registry, svc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-wh-user", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
			"url":        "http://127.0.0.1/internal",
			"events":     []string{"sale.created"},
			"secret":     "secret",
		})
		req := httptest.NewRequest(http.MethodPost, "/registerWebhook", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("expected registerWebhook to fail for loopback url, got 200 body=%s", rec.Body.String())
		}
	})
}
