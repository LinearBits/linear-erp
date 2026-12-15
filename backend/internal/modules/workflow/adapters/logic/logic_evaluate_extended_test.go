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

type stubEvaluateDecisionTableService struct {
	stubLogicService
}

func (stubEvaluateDecisionTableService) EvaluateDecisionDraft(_ context.Context, logicKey string, content []byte, input map[string]any) (any, error) {
	return map[string]any{"logicKey": logicKey, "content": string(content), "input": input}, nil
}

func (stubEvaluateDecisionTableService) EvaluateDecisionTable(_ context.Context, id string, input map[string]any) (any, error) {
	return map[string]any{
		"tableId": id,
		"output":  map[string]any{"approved": true},
		"input":   input,
	}, nil
}

func testEvaluateDecisionTableHTTP() *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:            stubEvaluateDecisionTableService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return nil },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
}

func TestEvaluateDecisionTable_HTTP(t *testing.T) {
	h := testEvaluateDecisionTableHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/decision-tables/{id}/evaluate", h.EvaluateDecisionTable)

	body := bytes.NewBufferString(`{"input":{"amount":100}}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/decision-tables/dt-1/evaluate", body)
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
	if env.Data["tableId"] != "dt-1" {
		t.Fatalf("unexpected payload: %#v", env.Data)
	}
}

func TestSimulateLogic_HTTP_DryRun(t *testing.T) {
	h := testLogicHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/simulate", h.SimulateLogic)

	body := bytes.NewBufferString(`{"input":{"amount":50}}`)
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
		t.Fatalf("unexpected simulate result: %#v", env.Data)
	}
}

func TestEvaluateDecisionDraft_HTTP(t *testing.T) {
	h := testEvaluateDecisionTableHTTP()
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/decision-tables/evaluate", h.EvaluateDecisionDraft)

	body := bytes.NewBufferString(`{"content":{"nodes":[],"edges":[]},"input":{"amount":100}}`)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/pricing.resolve/decision-tables/evaluate", body)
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
	if env.Data["logicKey"] != "pricing.resolve" || env.Data["content"] != `{"nodes":[],"edges":[]}` {
		t.Fatalf("unexpected payload: %#v", env.Data)
	}
}

// Trying out an unsaved document is an editor's action: a viewer is refused
// before the service evaluates anything.
func TestEvaluateDecisionDraft_HTTP_ViewersAreRefused(t *testing.T) {
	h := NewLogicHTTP(LogicHTTPDeps{
		Svc:            stubEvaluateDecisionTableService{},
		VerifyTenant:   func(*http.Request) error { return nil },
		CheckLogicView: func(context.Context) error { return nil },
		CheckLogicEdit: func(context.Context) error { return apperr.Forbidden("logic edit required") },
		RespondErr:     platformhttp.RespondError,
		DecodeJSON:     platformhttp.DecodeJSON,
	})
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/logic/{logicKey}/decision-tables/evaluate", h.EvaluateDecisionDraft)
	req := httptest.NewRequest(http.MethodPost, "/tenants/tenant-1/logic/pricing.resolve/decision-tables/evaluate",
		bytes.NewBufferString(`{"content":{"nodes":[],"edges":[]},"input":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}
}
