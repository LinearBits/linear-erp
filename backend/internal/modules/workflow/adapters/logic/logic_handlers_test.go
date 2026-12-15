package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func testLogicHTTP() *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:            stubLogicService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		CheckLogicPublish: func(context.Context) error {
			return nil
		},
		RespondErr: platformhttp.RespondError,
		DecodeJSON: platformhttp.DecodeJSON,
	})
}

func TestLogicServiceInterface(t *testing.T) {
	var _ LogicService = stubLogicService{}
}

func TestSimulateLogic_returnsResult(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/simulate", h.SimulateLogic)

	body := bytes.NewBufferString(`{"input":{"amount":10}}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/simulate", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data["result"] != "simulated" {
		t.Fatalf("unexpected body: %#v", env.Data)
	}
}

func TestExecuteLogic_routeRegistered(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/execute", h.ExecuteLogic)

	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/execute", bytes.NewBufferString(`{"input":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("execute route not registered")
	}
}

func TestListLogicExecutions_responseShape(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/logic/{logicKey}/executions", h.ListLogicExecutions)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/logic/demo/executions", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	execs, ok := env.Data["executions"].([]any)
	if !ok || len(execs) != 1 {
		t.Fatalf("expected executions array, got %#v", env.Data)
	}
}

func TestLogicHandlersCoverage_ListLogicCatalogRoute(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/logic/catalog", h.ListLogicCatalog)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/logic/catalog", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("logic catalog route not registered")
	}
}

func TestGetLogicBundle_responseShape(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/logic/{logicKey}", h.GetLogicBundle)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/logic/demo", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Data["logicKey"] != "demo" {
		t.Fatalf("unexpected bundle: %#v", env.Data)
	}
}

func TestSimulateLogic_rejectsMissingTenant(t *testing.T) {
	h := NewLogicHTTP(LogicHTTPDeps{
		Svc: stubLogicService{},
		VerifyTenant: func(*http.Request) error {
			return apperr.Unauthorized("tenant required")
		},
		CheckLogicView: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/simulate", h.SimulateLogic)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/demo/simulate", bytes.NewBufferString(`{"input":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatal("expected auth failure")
	}
}

func TestLogicExecutionListLimit(t *testing.T) {
	if logicExecutionListLimit("") != 50 || logicExecutionListLimit("0") != 20 || logicExecutionListLimit("500") != 200 {
		t.Fatal("limit bounds")
	}
	if logicExecutionListLimit("bad") != 50 || logicExecutionListLimit("12") != 12 {
		t.Fatal("limit parse")
	}
}
