//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/integfixtures"
)

const (
	returnIntTenantID  = testutil.FlowTestTenantUUID2
	returnIntCompanyID = testutil.FlowTestCompanyID2
)

func withReturnIntegrationScope(next http.Handler) http.Handler {
	return testutil.NewIntegrationScopeMiddleware(returnIntTenantID, returnIntCompanyID, "it-return-user", "tenant_admin")(next)
}

func ensureReturnIntegrationFixtures(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, returnIntTenantID, returnIntCompanyID, "Return Integration Tenant", "Return Integration Company")
}

func TestReturnProcessingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("processVoidTransaction rejects invalid sale", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		ensureReturnIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		eventBus := events.NewBus()
		auditWriter := crud.NewRepoAuditWriter(entityRepo)
		crudPort := crud.NewCRUDPort(entityRepo)
		salesSvc := salesservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, Audit: auditWriter, TxMgr: txMgr}),
		)

		registry := functions.NewRegistry()
		integfixtures.WireCheckoutCommands(registry, salesSvc)
		salesservice.RegisterFunctions(registry, salesSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := withReturnIntegrationScope(fh.Routes())

		payload := map[string]any{
			"sale_id": "nonexistent-sale-id",
			"reason":  "integration test void",
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/processVoidTransaction", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatal("processVoidTransaction unexpectedly succeeded for invalid sale")
		}
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for invalid sale, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
