//go:build integration

package http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	apikeyshttp "github.com/LinearBits/linear-erp/internal/modules/apikeys/handlers/http"
	apikeysrepo "github.com/LinearBits/linear-erp/internal/modules/apikeys/repository"
	apikeysservice "github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAPIKeysHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("create and list api keys", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedFlowAPIKeyUser(ctx, t, db, tenantID)

		repo := apikeysrepo.NewRepository(db)
		svc := apikeysservice.NewService(repo)
		routes := apikeyshttp.NewRoutes(svc, permissiveIntegrationAuthPort{})

		r := chi.NewRouter()
		r.Post("/companies/{companyId}/api-keys", routes.HandleCreateAPIKey)
		r.Get("/companies/{companyId}/api-keys", routes.HandleListAPIKeys)
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, testutil.FlowAPIKeyUserID, "tenant_admin")(r)

		createBody, _ := json.Marshal(map[string]any{
			"name":   "Flow Integration Key",
			"scopes": []string{"read:inventory"},
		})
		createReq := httptest.NewRequest(http.MethodPost, "/companies/"+companyID+"/api-keys", bytes.NewReader(createBody))
		createReq.Header.Set("Content-Type", "application/json")
		createRec := httptest.NewRecorder()
		handler.ServeHTTP(createRec, createReq)
		if createRec.Code != http.StatusCreated {
			t.Fatalf("create api key status=%d body=%s", createRec.Code, createRec.Body.String())
		}

		var createEnvelope map[string]any
		if err := json.Unmarshal(createRec.Body.Bytes(), &createEnvelope); err != nil {
			t.Fatalf("decode create response: %v", err)
		}
		created, ok := createEnvelope["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data envelope, got %#v", createEnvelope)
		}
		if created["name"] != "Flow Integration Key" {
			t.Fatalf("expected name Flow Integration Key, got %#v", created["name"])
		}
		if created["key"] == nil || created["key"] == "" {
			t.Fatalf("expected raw key in create response, got %#v", created)
		}

		listReq := httptest.NewRequest(http.MethodGet, "/companies/"+companyID+"/api-keys", nil)
		listRec := httptest.NewRecorder()
		handler.ServeHTTP(listRec, listReq)
		if listRec.Code != http.StatusOK {
			t.Fatalf("list api keys status=%d body=%s", listRec.Code, listRec.Body.String())
		}
	})

	t.Run("create rejects empty name", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedFlowAPIKeyUser(ctx, t, db, tenantID)

		repo := apikeysrepo.NewRepository(db)
		svc := apikeysservice.NewService(repo)
		routes := apikeyshttp.NewRoutes(svc, permissiveIntegrationAuthPort{})

		r := chi.NewRouter()
		r.Post("/companies/{companyId}/api-keys", routes.HandleCreateAPIKey)
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, testutil.FlowAPIKeyUserID, "tenant_admin")(r)

		body, _ := json.Marshal(map[string]any{
			"name":   "   ",
			"scopes": []string{"read:inventory"},
		})
		req := httptest.NewRequest(http.MethodPost, "/companies/"+companyID+"/api-keys", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK || rec.Code == http.StatusCreated {
			t.Fatalf("expected create to fail for empty name, got %d body=%s", rec.Code, rec.Body.String())
		}
	})
}
