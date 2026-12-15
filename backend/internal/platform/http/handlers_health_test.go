package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type stubHealthPGPool struct {
	pingErr error
	stat    *pgxpool.Stat
}

func (s *stubHealthPGPool) Ping(ctx context.Context) error {
	if s.pingErr != nil {
		return s.pingErr
	}
	return nil
}

func (s *stubHealthPGPool) Stat() *pgxpool.Stat {
	// Do not return &pgxpool.Stat{} — pgx Stat methods require a real pool-backed value.
	return s.stat
}

func TestClassifyPingError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"canceled", context.Canceled, "context_canceled"},
		{"deadline", context.DeadlineExceeded, "deadline_exceeded"},
		{"refused", errors.New("dial tcp 127.0.0.1:5432: connection refused"), "connection_refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := classifyPingError(tt.err); got != tt.want {
				t.Fatalf("classifyPingError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPoolSnapshotMap_nil(t *testing.T) {
	t.Parallel()
	got := poolSnapshotMap(nil)
	if len(got) != 0 {
		t.Fatalf("expected empty map, got %#v", got)
	}
}

func TestHealthHandler_dbPingFailsStill200(t *testing.T) {
	t.Parallel()
	stub := &stubHealthPGPool{pingErr: errors.New("dial tcp 127.0.0.1:5432: connection refused")}
	h := HealthHandler(stub)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200 (liveness is process-only)", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status=%v, want ok", body["status"])
	}
}

func TestReadinessHandler_dbPingFails503(t *testing.T) {
	t.Parallel()
	stub := &stubHealthPGPool{pingErr: context.DeadlineExceeded}
	h := ReadinessHandler(stub, nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "not_ready" {
		t.Fatalf("status=%v, want not_ready", body["status"])
	}
	if body["probe_error_class"] != "deadline_exceeded" {
		t.Fatalf("probe_error_class=%v", body["probe_error_class"])
	}
}

func TestReadinessHandler_degradedJobs503(t *testing.T) {
	t.Parallel()
	stub := &stubHealthPGPool{}
	jobs := JobStatuses(func() map[string]string {
		return map[string]string{"matview": "recent_failure"}
	})
	h := ReadinessHandler(stub, nil, jobs, nil)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "not_ready" {
		t.Fatalf("status=%v, want not_ready", body["status"])
	}
}

func TestReadinessHandler_degradedExtraChecks503(t *testing.T) {
	t.Parallel()
	stub := &stubHealthPGPool{}
	extra := ReadinessChecks(func() map[string]string {
		return map[string]string{"audit_backlog": "degraded"}
	})
	h := ReadinessHandler(stub, nil, nil, extra)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "not_ready" {
		t.Fatalf("status=%v, want not_ready", body["status"])
	}
}

func TestReadinessHandler_allOK(t *testing.T) {
	t.Parallel()
	stub := &stubHealthPGPool{}
	h := ReadinessHandler(stub, nil, func() map[string]string {
		return map[string]string{"j": "ok"}
	}, func() map[string]string {
		return map[string]string{"audit_backlog": "ok"}
	})
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "ready" {
		t.Fatalf("status=%v, want ready", body["status"])
	}
	// Public endpoint: no connection-pool counters and no job names.
	if _, has := body["pool"]; has {
		t.Fatalf("readyz exposes pool counters: %v", body["pool"])
	}
	jobs, _ := body["jobs"].(map[string]any)
	if len(jobs) != 1 || jobs["background_jobs"] != "ok" {
		t.Fatalf("readyz jobs = %v, want only the summary", body["jobs"])
	}
}

func TestReadinessHandler_dynamicChecks(t *testing.T) {
	stub := &stubHealthPGPool{}

	RegisterReadinessCheck("dynamic_test_check_degraded", func(ctx context.Context) string {
		return "degraded"
	})
	defer func() {
		readinessChecksMu.Lock()
		delete(readinessChecks, "dynamic_test_check_degraded")
		readinessChecksMu.Unlock()
	}()

	h := ReadinessHandler(stub, nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["status"] != "not_ready" {
		t.Fatalf("status=%v, want not_ready due to dynamic check", body["status"])
	}
	checks, ok := body["checks"].(map[string]any)
	if !ok {
		t.Fatalf("checks missing")
	}
	if checks["dynamic_test_check_degraded"] != "degraded" {
		t.Fatalf("expected dynamic check to be in checks: %v", checks)
	}
}
