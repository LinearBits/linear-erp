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
	"github.com/LinearBits/linear-erp/internal/modules/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/commands"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type flowWorkflowPort struct {
	lastReq plugincaps.WorkflowExecutionRequest
	status  string
}

func (p *flowWorkflowPort) ExecuteByTrigger(_ context.Context, req plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	p.lastReq = req
	return plugincaps.WorkflowExecutionResult{ExecutionID: "flow-exec-1", Queued: true}, nil
}

func (p *flowWorkflowPort) GetExecutionStatus(_ context.Context, executionID string) (map[string]any, error) {
	status := p.status
	if status == "" {
		status = "queued"
	}
	return map[string]any{
		"execution_id": executionID,
		"status":       status,
	}, nil
}

func wireWorkflowCommands(registry *functions.Registry, wfPort plugincaps.WorkflowExecutePort) {
	svcReg := pluginkit.NewServiceRegistry()
	pluginkit.RegisterCapability(svcReg, pluginkit.WorkflowCapability, wfPort)
	bus := commands.NewBus(nil)
	commands.WireBus(bus, commands.WireDeps{Registry: svcReg})
	commands.AttachToRegistry(registry, bus)
}

func TestWorkflowExecutionHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("executeWorkflow queues execution via stub workflow port", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		wfPort := &flowWorkflowPort{}
		registry := functions.NewRegistry()
		wireWorkflowCommands(registry, wfPort)

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-wf-user", "tenant_admin")(
			fh.Routes(),
		)

		payload := map[string]any{
			"tenant_id":   tenantID,
			"company_id":  companyID,
			"workflow_id": "wf-flow-1",
			"trigger":     "order.created",
			"entity_id":   "order-1",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/executeWorkflow", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("executeWorkflow status=%d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data envelope, got %#v", resp)
		}
		if data["ExecutionID"] != "flow-exec-1" && data["execution_id"] != "flow-exec-1" {
			t.Fatalf("expected execution_id flow-exec-1, got %#v", data)
		}
		queued, _ := data["Queued"].(bool)
		if !queued {
			if q, ok := data["queued"].(bool); ok {
				queued = q
			}
		}
		if !queued {
			t.Fatalf("expected queued=true, got %#v", data)
		}

		if wfPort.lastReq.TenantID != tenantID {
			t.Fatalf("workflow port tenant_id=%q want %q", wfPort.lastReq.TenantID, tenantID)
		}
		if wfPort.lastReq.WorkflowID != "wf-flow-1" {
			t.Fatalf("workflow port workflow_id=%q want wf-flow-1", wfPort.lastReq.WorkflowID)
		}
		if wfPort.lastReq.Trigger != "order.created" {
			t.Fatalf("workflow port trigger=%q want order.created", wfPort.lastReq.Trigger)
		}
	})

	t.Run("executeWorkflow rejects missing workflow_id", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

		entityRepo := repository.NewPostgresEntityRepository(db)
		registry := functions.NewRegistry()
		wireWorkflowCommands(registry, &flowWorkflowPort{})

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-wf-user", "tenant_admin")(fh.Routes())

		body, _ := json.Marshal(map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
		})
		req := httptest.NewRequest(http.MethodPost, "/executeWorkflow", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code == http.StatusOK {
			t.Fatalf("expected validation error, got 200 body=%s", rec.Body.String())
		}
	})

	t.Run("workflow port reports execution status transition", func(t *testing.T) {
		wfPort := &flowWorkflowPort{status: "completed"}
		status, err := wfPort.GetExecutionStatus(context.Background(), "flow-exec-1")
		if err != nil {
			t.Fatalf("GetExecutionStatus: %v", err)
		}
		if status["status"] != "completed" {
			t.Fatalf("expected status completed, got %#v", status["status"])
		}
	})
}

func TestWorkflowEngineHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("executeWorkflow queues via real workflow service", func(t *testing.T) {
		db, ctx, cancel := openFlowIntegrationDB(t)
		defer cancel()

		tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
		testutil.SeedMinimalWorkflowFixture(ctx, t, db, tenantID, companyID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		// The module wires the package authorization ports from the registry.
		workflow.NewModule(httpTestDeps(crudPort))
		wfRepo := workflow.NewRepository(db)
		// The workflow module installs its authorizer when it is built; this
		// test builds the service alone.
		workflow.SetAuthorizationPort(permissiveIntegrationAuthPort{})
		wfSvc := workflow.NewService(workflow.ServiceDeps{Repo: wfRepo, CRUD: crudPort, Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})
		t.Cleanup(func() { wfSvc.StopFlagCache() })

		// Ensure GetWorkflow can read the seeded row under tenant scope.
		scoped := tenant.WithScope(ctx, tenant.Scope{
			TenantID:  tenantID,
			CompanyID: companyID,
			UserID:    "it-wf-engine",
			Role:      "tenant_admin",
		})
		if _, err := wfSvc.GetWorkflow(scoped, testutil.FlowWorkflowID); err != nil {
			t.Fatalf("seeded workflow not readable: %v", err)
		}

		registry := functions.NewRegistry()
		wireWorkflowCommands(registry, workflow.NewWorkflowExecutePort(wfSvc))

		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: registry,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-wf-engine", "tenant_admin")(
			fh.Routes(),
		)

		body, _ := json.Marshal(map[string]any{
			"tenant_id":   tenantID,
			"company_id":  companyID,
			"workflow_id": testutil.FlowWorkflowID,
			"trigger":     "manual",
		})
		req := httptest.NewRequest(http.MethodPost, "/executeWorkflow", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("executeWorkflow status=%d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		data, ok := resp["data"].(map[string]any)
		if !ok {
			t.Fatalf("expected data envelope, got %#v", resp)
		}

		execID, _ := data["ExecutionID"].(string)
		if execID == "" {
			execID, _ = data["execution_id"].(string)
		}
		if execID == "" {
			t.Fatalf("expected non-empty execution id, got %#v", data)
		}

		queued, _ := data["Queued"].(bool)
		if !queued {
			if q, ok := data["queued"].(bool); ok {
				queued = q
			}
		}
		if !queued {
			t.Fatalf("expected queued=true from real engine, got %#v", data)
		}
	})
}
