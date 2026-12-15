package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMaxBodySizeMiddleware_RejectsOversizedContentLengthBeforeHandler(t *testing.T) {
	var reached bool
	handler := MaxBodySizeMiddleware(4)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", strings.NewReader("12345"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d body=%s", rec.Code, rec.Body.String())
	}
	if reached {
		t.Fatal("handler must not run for oversized Content-Length")
	}
}

func TestMaxBodySizeMiddleware_AllowsWithinLimitAndStillWrapsReads(t *testing.T) {
	handler := MaxBodySizeMiddleware(4)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if string(body) != "1234" {
			t.Fatalf("body=%q want 1234", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", strings.NewReader("1234"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestMaxBodySizeMiddleware_UsesUploadCeilingForTheUploadRoute(t *testing.T) {
	var reached bool
	handler := MaxBodySizeMiddleware(4)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/files", strings.NewReader("12345"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for an upload below the upload ceiling, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !reached {
		t.Fatal("handler should run for an upload below the upload ceiling")
	}
}

// A multipart label on any other route buys no larger body.
func TestMaxBodySizeMiddleware_MultipartLabelElsewhereKeepsTheNormalLimit(t *testing.T) {
	for _, target := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/entities/Product"},
		{http.MethodPost, "/api/v1/functions/createSale"},
		{http.MethodPost, "/api/v1/public/auth/login"},
		{http.MethodPut, "/api/v1/files"},
		{http.MethodPost, "/api/v1/files/extra"},
	} {
		handler := MaxBodySizeMiddleware(4)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatalf("%s %s: handler ran with a body over the limit", target.method, target.path)
		}))
		req := httptest.NewRequest(target.method, target.path, strings.NewReader("12345"))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("%s %s: got %d, want 413", target.method, target.path, rec.Code)
		}
	}
}

func TestMaxBodySizeMiddleware_RejectsOversizedJSONBodyWithProblemDetails(t *testing.T) {
	handler := MaxBodySizeMiddleware(8)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run for oversized JSON body")
	}))

	body := strings.Repeat(`{"x":`, 3) + `"value"` + strings.Repeat("}", 3)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("expected problem+json Content-Type, got %q", ct)
	}
	respBody := rec.Body.String()
	for _, field := range []string{`"type"`, `"title"`, `"status"`, `"detail"`} {
		if !strings.Contains(respBody, field) {
			t.Fatalf("expected RFC 7807 field %s in body: %s", field, respBody)
		}
	}
}
