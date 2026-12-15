package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestHandleSetLogLevel_InvalidJSON_UsesStandardErrorShape(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/admin/log-level", strings.NewReader(`{"level":`))
	w := httptest.NewRecorder()

	HandleSetLogLevel(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `"error"`) || !strings.Contains(body, `"code"`) || !strings.Contains(body, `"message"`) {
		t.Fatalf("expected standardized error shape, got: %s", body)
	}
}

func TestRequireJSONContentType_UsesUnsupportedMediaTypeAndErrorEnvelope(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := RequireJSONContentType(next)

	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		req := httptest.NewRequest(method, "/x", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "text/plain")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if w.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("%s: expected 415, got %d", method, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, `"error"`) || !strings.Contains(body, `"code"`) || !strings.Contains(body, `"message"`) {
			t.Fatalf("%s: expected standardized error shape, got: %s", method, body)
		}
	}
}

func TestRespondError_IncludesRFC7807ProblemDetailFields(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/Product/", nil)
	w := httptest.NewRecorder()

	RespondError(w, req, apperr.Forbidden("insufficient permissions"))

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}

	var body ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Type == "" {
		t.Fatal("expected error.type (RFC 7807 type URI)")
	}
	if body.Error.Title == "" {
		t.Fatal("expected error.title (RFC 7807 title)")
	}
	if body.Error.Status != http.StatusForbidden {
		t.Fatalf("expected error.status=403, got %d", body.Error.Status)
	}
	if body.Error.Detail == "" {
		t.Fatal("expected error.detail (RFC 7807 detail)")
	}
	if body.Error.Code == "" || body.Error.Message == "" {
		t.Fatalf("expected legacy code/message fields for clients, got code=%q message=%q", body.Error.Code, body.Error.Message)
	}
}
