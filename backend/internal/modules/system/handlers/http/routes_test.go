package systemhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

const sampleLogsBody = `{"logs":[{"level":1,"category":"test","message":"hello"}]}`

const sampleWebVitalsBody = `{"metric":"LCP","value":1.2,"rating":"good","delta":0.1,"id":"v1","navigationType":"navigate","scope":"admin","url":"/dashboard","ts":1234567890}`

func systemRouter() *chi.Mux {
	r := chi.NewRouter()
	NewRoutes(authztest.RealAuthorizationPort()).Mount(r)
	return r
}

func publicSystemRouter() *chi.Mux {
	r := chi.NewRouter()
	NewRoutes(authztest.RealAuthorizationPort()).MountPublic(r)
	return r
}

func TestHandleLogs_Unauthenticated(t *testing.T) {
	router := systemRouter()

	req := httptest.NewRequest(http.MethodPost, "/logs", strings.NewReader(sampleLogsBody))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated request, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleLogs_ForbiddenWithoutAuditLogCreate(t *testing.T) {
	router := systemRouter()

	req := httptest.NewRequest(http.MethodPost, "/logs", strings.NewReader(sampleLogsBody))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.ScopedContext(t, "tenant-test", "company-test", "user-test", "customer"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for customer role, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleLogs_AuthenticatedManager(t *testing.T) {
	router := systemRouter()

	req := httptest.NewRequest(http.MethodPost, "/logs", strings.NewReader(sampleLogsBody))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.ScopedContext(t, "tenant-test", "company-test", "user-test", "manager"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for manager role, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleWebVitals_PublicSmoke(t *testing.T) {
	router := publicSystemRouter()

	req := httptest.NewRequest(http.MethodPost, "/system/web-vitals", strings.NewReader(sampleWebVitalsBody))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for anonymous web vitals beacon, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleLogs_RejectsOversizedBatch(t *testing.T) {
	router := systemRouter()

	entries := strings.Repeat(`{"level":1,"message":"x"},`, maxLogBatchSize+1)
	body := `{"logs":[` + strings.TrimSuffix(entries, ",") + `]}`
	req := httptest.NewRequest(http.MethodPost, "/logs", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.ScopedContext(t, "tenant-test", "company-test", "user-test", "manager"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for an oversized batch, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleLogs_RejectsUnknownLevel(t *testing.T) {
	router := systemRouter()

	req := httptest.NewRequest(http.MethodPost, "/logs", strings.NewReader(`{"logs":[{"level":9,"message":"x"}]}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.ScopedContext(t, "tenant-test", "company-test", "user-test", "manager"))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code < 400 || rec.Code >= 500 {
		t.Fatalf("expected 4xx for an unknown level, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestHandleWebVitals_RejectsInvalidSamples(t *testing.T) {
	cases := map[string]string{
		"missing metric":  `{"value":1,"rating":"good","scope":"admin"}`,
		"unknown metric":  `{"metric":"XYZ","value":1,"rating":"good","scope":"admin"}`,
		"unknown rating":  `{"metric":"LCP","value":1,"rating":"great","scope":"admin"}`,
		"unknown scope":   `{"metric":"LCP","value":1,"rating":"good","scope":"shop"}`,
		"negative value":  `{"metric":"LCP","value":-1,"rating":"good","scope":"admin"}`,
		"unknown field":   `{"metric":"LCP","value":1,"rating":"good","scope":"admin","extra":"x"}`,
		"unknown navType": `{"metric":"LCP","value":1,"rating":"good","scope":"admin","navigationType":"teleport"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/system/web-vitals", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			publicSystemRouter().ServeHTTP(rec, req)
			if rec.Code < 400 || rec.Code >= 500 {
				t.Fatalf("expected 4xx, got %d (body: %s)", rec.Code, rec.Body.String())
			}
		})
	}
}
