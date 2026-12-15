package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestRecoveryMiddleware_NoPanic(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := RecoveryMiddleware(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logging.WithRequestID(req.Context(), "req-1"))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("body = %q, want ok", rec.Body.String())
	}
}

func TestRecoveryMiddleware_PanicRecovered(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	})
	h := RecoveryMiddleware(next)

	req := httptest.NewRequest(http.MethodGet, "/foo", nil)
	req = req.WithContext(logging.WithRequestID(req.Context(), "req-panic"))
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %s, want application/problem+json", ct)
	}
	var body ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != string(apperr.CodeInternal) {
		t.Errorf("error.code = %s, want %s", body.Error.Code, apperr.CodeInternal)
	}
	if body.Error.ErrorCode != apperr.ErrCodePanic {
		t.Errorf("error_code = %d, want %d", body.Error.ErrorCode, apperr.ErrCodePanic)
	}
	if body.Error.RequestID != "req-panic" {
		t.Errorf("request_id = %q, want req-panic", body.Error.RequestID)
	}
}
