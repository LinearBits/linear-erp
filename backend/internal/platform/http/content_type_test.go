package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireJSONContentType_allowsJSON(t *testing.T) {
	t.Parallel()
	mw := RequireJSONContentType(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestRequireJSONContentType_rejectsUnexpectedType(t *testing.T) {
	t.Parallel()
	mw := RequireJSONContentType(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next should not run")
	}))
	req := httptest.NewRequest(http.MethodPut, "/", nil)
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestConfigureTimeouts_updatesGlobals(t *testing.T) {
	defer ConfigureTimeouts(30, 120, 60, 120)
	ConfigureTimeouts(7, 8, 9, 10)
	var invoked bool
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { invoked = true })
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	CRUDTimeout(h).ServeHTTP(rec, req)
	if !invoked {
		t.Fatal("expected timeout middleware to invoke inner handler")
	}
}
