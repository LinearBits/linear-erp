package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubDecisionTableLogicService struct {
	stubLogicService
}

func (stubDecisionTableLogicService) ListAllDecisionTables(_ context.Context) (any, error) {
	return []any{map[string]any{"id": "dt-custom-1", "logicKey": "custom.shipping_tier", "name": "Shipping tier", "isCustom": true, "published": true}}, nil
}

func (stubDecisionTableLogicService) ListDecisionTables(_ context.Context, logicKey string) (any, error) {
	return []any{map[string]any{"id": "dt-1", "logicKey": logicKey, "name": "Sample table"}}, nil
}

func (stubDecisionTableLogicService) CreateDecisionTable(_ context.Context, logicKey string, req UpsertDecisionTableRequest) (any, error) {
	return map[string]any{"id": "dt-new", "logicKey": logicKey, "name": req.Name}, nil
}

func (stubDecisionTableLogicService) GetDecisionTable(_ context.Context, id string) (any, error) {
	return map[string]any{"id": id, "name": "Sample table"}, nil
}

func (stubDecisionTableLogicService) DeleteDecisionTable(_ context.Context, _ string) error {
	return nil
}

func testDecisionTableHTTP() *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:            stubDecisionTableLogicService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
}

func TestListDecisionTables_HTTP(t *testing.T) {
	h := testDecisionTableHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/logic/{logicKey}/decision-tables", h.ListDecisionTables)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/logic/pricing/decision-tables", nil)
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
	tables, ok := env.Data["decisionTables"].([]any)
	if !ok || len(tables) != 1 {
		t.Fatalf("unexpected decisionTables: %#v", env.Data)
	}
}

func TestListAllDecisionTables_HTTP(t *testing.T) {
	h := testDecisionTableHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/decision-tables", h.ListAllDecisionTables)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/decision-tables", nil)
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
	tables, ok := env.Data["decisionTables"].([]any)
	if !ok || len(tables) != 1 {
		t.Fatalf("unexpected decisionTables: %#v", env.Data)
	}
}

func TestCreateDecisionTable_HTTP(t *testing.T) {
	h := testDecisionTableHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/decision-tables", h.CreateDecisionTable)

	body := bytes.NewBufferString(`{"name":"New table","content":{}}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/pricing/decision-tables", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetDecisionTable_HTTP(t *testing.T) {
	h := testDecisionTableHTTP()
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/decision-tables/{id}", h.GetDecisionTable)

	req := httptest.NewRequest(http.MethodGet, "/tenants/tenant-1/decision-tables/dt-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteDecisionTable_HTTP(t *testing.T) {
	h := testDecisionTableHTTP()
	r := chi.NewRouter()
	r.Delete("/tenants/{tenantId}/decision-tables/{id}", h.DeleteDecisionTable)

	req := httptest.NewRequest(http.MethodDelete, "/tenants/tenant-1/decision-tables/dt-1", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
