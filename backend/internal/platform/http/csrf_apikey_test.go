package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A server-side integration sends its key in X-API-Key and no Origin. Its
// writes were refused with "Missing origin" while its reads worked.
func TestOriginCheckMiddleware_APIKeyHeaderSkipsOrigin(t *testing.T) {
	h := OriginCheckMiddleware([]string{"https://erp.example.com"})(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
	))
	post := func(set func(*http.Request)) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product", nil)
		set(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := post(func(r *http.Request) { r.Header.Set("X-API-Key", "lb_live_abc") }); code != http.StatusNoContent {
		t.Fatalf("X-API-Key write without Origin: %d", code)
	}
	// A present Origin is still checked, and a header that is not an API key
	// does not count.
	if code := post(func(r *http.Request) {
		r.Header.Set("X-API-Key", "lb_live_abc")
		r.Header.Set("Origin", "https://evil.example.net")
	}); code != http.StatusForbidden {
		t.Fatalf("X-API-Key write from a foreign Origin: %d", code)
	}
	if code := post(func(r *http.Request) { r.Header.Set("X-API-Key", "something-else") }); code != http.StatusForbidden {
		t.Fatalf("write without a credential header or Origin: %d", code)
	}
}

func TestOriginCheckMiddleware_NilExemptIsIgnored(t *testing.T) {
	h := OriginCheckMiddleware([]string{"https://erp.example.com"}, nil)(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
	))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product", nil)
	req.Header.Set("Origin", "https://erp.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
}
