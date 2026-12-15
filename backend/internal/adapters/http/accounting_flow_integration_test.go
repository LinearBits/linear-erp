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
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	accountingIntTenantID  = testutil.FlowTestTenantUUID2
	accountingIntCompanyID = testutil.FlowTestCompanyID2
)

func withAccountingIntegrationScope(next http.Handler) http.Handler {
	return testutil.NewIntegrationScopeMiddleware(accountingIntTenantID, accountingIntCompanyID, "it-accounting-user", "tenant_admin")(next)
}

func ensureAccountingIntegrationFixtures(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, accountingIntTenantID, accountingIntCompanyID, "Accounting Integration Tenant", "Accounting Integration Company")
	testutil.SeedAccountingFixtures(ctx, t, db, accountingIntTenantID, accountingIntCompanyID)
}

func TestAccountingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	// An invoice is journaled by its save hook; ProcessInvoiceAccounting is
	// what that hook runs.
	t.Run("an invoice posts its journal, and a missing one is refused", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		ensureAccountingIntegrationFixtures(ctx, t, db)

		crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)}),
			finrepo.NewRepository(db),
		)
		scoped := tenant.WithScope(ctx, tenant.Scope{
			TenantID: accountingIntTenantID, CompanyID: accountingIntCompanyID, UserID: "it-accounting-user", Role: "tenant_admin",
		})
		out, err := financeSvc.ProcessInvoiceAccounting(scoped, financetypes.ProcessInvoiceAccountingRequest{InvoiceID: testutil.AccountingInvoiceID})
		if err != nil || !out.Success || out.JournalID == "" {
			t.Fatalf("ProcessInvoiceAccounting = %+v, %v", out, err)
		}
		if _, err := financeSvc.ProcessInvoiceAccounting(scoped, financetypes.ProcessInvoiceAccountingRequest{
			InvoiceID: "c1000003-0003-4003-8003-000000009999",
		}); err == nil {
			t.Fatal("a missing invoice must be refused")
		}
	})

	t.Run("getFinanceMetrics returns metrics", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()
		ensureAccountingIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		eventBus := events.NewBus()
		crudPort := crud.NewCRUDPort(entityRepo)
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
				Config:   testutil.Config(),
				EventBus: eventBus,
				TxMgr:    typedrepo.NewTxManager(db),
			}),
			finrepo.NewRepository(db),
		)

		registry := functions.NewRegistry()
		financeservice.RegisterFunctions(registry, financeSvc)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := withAccountingIntegrationScope(fh.Routes())

		payload := map[string]any{
			"tenant_id":  accountingIntTenantID,
			"company_id": accountingIntCompanyID,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/getFinanceMetrics", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("getFinanceMetrics response: %d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp["data"] == nil {
			t.Fatalf("expected data in response, got %v", resp)
		}
		_ = ctx
	})
}
