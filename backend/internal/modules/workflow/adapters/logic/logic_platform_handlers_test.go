package logic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

type stubPlatformLogicService struct {
	stubLogicService
}

func (stubPlatformLogicService) ListPlatformLogicCatalog(_ context.Context) any {
	return []any{map[string]any{"logicKey": "platform.pricing", "title": "Platform Pricing"}}
}

func (stubPlatformLogicService) GetPlatformLogicBundle(_ context.Context, logicKey string) (any, error) {
	return map[string]any{"logicKey": logicKey, "version": 1, "source": "platform"}, nil
}

func testPlatformLogicHTTP() *LogicHTTP {
	return NewLogicHTTP(LogicHTTPDeps{
		Svc:                    stubPlatformLogicService{},
		CheckPlatformLogicRead: func(context.Context) error { return nil },
		RespondErr:             platformhttp.RespondError,
		DecodeJSON:             platformhttp.DecodeJSON,
	})
}

func TestListPlatformLogicCatalog_HTTP(t *testing.T) {
	h := testPlatformLogicHTTP()
	r := chi.NewRouter()
	r.Get("/platform/logic/catalog", h.ListPlatformLogicCatalog)

	req := httptest.NewRequest(http.MethodGet, "/platform/logic/catalog", nil)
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
	entries, ok := env.Data["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("unexpected catalog: %#v", env.Data)
	}
}

func TestGetPlatformLogicBundle_HTTP(t *testing.T) {
	h := testPlatformLogicHTTP()
	r := chi.NewRouter()
	r.Get("/platform/logic/{logicKey}", h.GetPlatformLogicBundle)

	req := httptest.NewRequest(http.MethodGet, "/platform/logic/platform.pricing", nil)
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
	if env.Data["logicKey"] != "platform.pricing" {
		t.Fatalf("unexpected bundle: %#v", env.Data)
	}
}
