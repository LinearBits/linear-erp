package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestIntegrationsHandler_InvokeLLM_NoAIProvider_Forbidden(t *testing.T) {
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz)
	handler := h.Routes()
	body := []byte(`{"prompt":"hello"}`)
	req := httptest.NewRequest(http.MethodPost, "/InvokeLLM", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "manager")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rr.Code)
	}

	var envelope map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}

	errObj, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object in response envelope; got %v", envelope)
	}

	if errObj["code"] == nil {
		t.Errorf("expected an error code; got %v", errObj)
	}
}

func TestIntegrationsHandler_GenerateImage_NoAIProvider_Forbidden(t *testing.T) {
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz)
	handler := h.Routes()
	req := httptest.NewRequest(http.MethodPost, "/GenerateImage", bytes.NewReader([]byte(`{"prompt":"inventory hero"}`)))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "manager")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body = %s", rr.Code, http.StatusForbidden, rr.Body.String())
	}

	var envelope map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	errObj, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object in response envelope; got %v", envelope)
	}
	if errObj["code"] == nil {
		t.Fatalf("expected an error code; got %v", errObj)
	}
}

// testNoAI is the AI port of a deployment where no plugin provides AI: every
// call returns the capability-unavailable error.
var testNoAI = pluginkit.AIFromRegistry(pluginkit.NewServiceRegistry())
