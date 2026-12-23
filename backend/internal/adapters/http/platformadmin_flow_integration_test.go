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
	"github.com/LinearBits/linear-erp/internal/modules/platformadmin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPlatformAdminHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("getSystemHealth succeeds for platform_admin", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		_, _ = ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		registry := functions.NewRegistry()
		platformadmin.RegisterFunctions(registry, db, nil, nil, nil)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		// platform_admin role satisfies IsSuperAdmin(); empty tenant also satisfies IsPlatformSuperUser().
		handler := testutil.NewIntegrationScopeMiddleware("", "", "it-platform-admin", "platform_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{})
		req := httptest.NewRequest(http.MethodPost, "/getSystemHealth", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("getSystemHealth status=%d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data envelope, got %#v", resp)
		}
		if data["dbStatus"] == nil {
			t.Fatalf("expected dbStatus in health payload, got %#v", data)
		}
	})

	t.Run("getSystemHealth denies non-platform role", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		registry := functions.NewRegistry()
		platformadmin.RegisterFunctions(registry, db, nil, nil, nil)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-tenant-admin", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{})
		req := httptest.NewRequest(http.MethodPost, "/getSystemHealth", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("expected getSystemHealth to deny tenant_admin, got 200 body=%s", rec.Body.String())
		}
	})
}
