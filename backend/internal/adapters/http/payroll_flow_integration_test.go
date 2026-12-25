//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/payroll"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type payrollFlowFinancePost struct{ plugincaps.FinancePostPort }

func (payrollFlowFinancePost) PostJournalEntry(_ context.Context, _ plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	return plugincaps.JournalPostResult{Posted: true, EntryID: "je-payroll-flow"}, nil
}

func (payrollFlowFinancePost) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func TestPayrollHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("approvePayrollRun approves a calculated run", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedPayrollFixtures(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		txMgr := typedrepo.NewTxManager(db)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: txMgr})
		deps.Registry.Register(plugincaps.CapFinancePost, payrollFlowFinancePost{})

		registry := functions.NewRegistry()
		payrollservice.RegisterFunctions(registry, payrollservice.New(deps), payroll.NewPayrollRunPort(deps))

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "00000000-0000-4000-8000-000000000601", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{
			"payroll_run_id": testutil.PayrollRunID,
			"tenant_id":      tenantID,
			"company_id":     companyID,
		})
		req := httptest.NewRequest(http.MethodPost, "/approvePayrollRun", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("approvePayrollRun status=%d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data in response, got %#v", resp)
		}
		if data["processed"] != true {
			t.Fatalf("expected processed=true, got %#v", data)
		}
		if data["payslip_count"] != float64(1) {
			t.Fatalf("expected payslip_count=1, got %#v", data["payslip_count"])
		}
		if data["journal_entry_id"] != "je-payroll-flow" {
			t.Fatalf("expected journal_entry_id, got %#v", data["journal_entry_id"])
		}
	})

	t.Run("approvePayrollRun rejects missing payroll_run_id", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedPayrollFixtures(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db})
		deps.Registry.Register(plugincaps.CapFinancePost, payrollFlowFinancePost{})

		registry := functions.NewRegistry()
		payrollservice.RegisterFunctions(registry, payrollservice.New(deps), payroll.NewPayrollRunPort(deps))

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "00000000-0000-4000-8000-000000000601", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
		})
		req := httptest.NewRequest(http.MethodPost, "/approvePayrollRun", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assertFlowHTTPFailure(t, rec, "approvePayrollRun with missing payroll_run_id")
	})
}
