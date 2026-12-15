package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestPreviewExpression_HTTP(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	r := chi.NewRouter()
	r.Post("/tenants/{tenantId}/expression/preview", h.PreviewExpression)

	body := bytes.NewBufferString(`{"expression":"1 + 1","context":{}}`)
	req := adminWorkflowHTTPRequest(http.MethodPost, "/tenants/tenant-1/expression/preview", body.String())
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
	if env.Data["result"] == nil {
		t.Fatalf("expected preview result, got %#v", env.Data)
	}
}

func TestListExpressionFunctions_HTTP(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/expression/functions", h.ListExpressionFunctions)

	req := adminWorkflowHTTPRequest(http.MethodGet, "/tenants/tenant-1/expression/functions", "")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			Functions []any `json:"functions"`
			Variables []any `json:"variables"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Data.Functions) == 0 {
		t.Fatal("expected non-empty functions catalog")
	}
	if len(env.Data.Variables) == 0 {
		t.Fatal("expected non-empty variables catalog")
	}
}
