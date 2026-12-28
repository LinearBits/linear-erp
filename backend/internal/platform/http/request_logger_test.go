package http

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func setupTestJSONSlog(t *testing.T, buf *bytes.Buffer, level slog.Level) {
	t.Helper()
	levelStr := "info"
	switch {
	case level <= slog.LevelDebug:
		levelStr = "debug"
	case level >= slog.LevelError:
		levelStr = "error"
	case level >= slog.LevelWarn:
		levelStr = "warn"
	}
	logging.Configure(logging.Config{Level: levelStr, Service: "test-svc", Env: "test-env", BuildSHA: "unknown", InstanceID: "unknown"})
	inner := slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(logging.NewTraceHandler(logging.NewContextAttrsHandler(inner))))
}

func TestRedactSensitive_JSON(t *testing.T) {
	body := `{"email":"user@example.com","password":"secret","nested":{"access_token":"x"}}`
	got := redactSensitive(body)
	if strings.Contains(strings.ToLower(got), "secret") ||
		strings.Contains(strings.ToLower(got), "access_token\":\"x") {
		t.Fatalf("expected sensitive fields redacted, got: %s", got)
	}
}

func TestSanitizeQueryString(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x?token=abc&name=alice", nil)
	got := sanitizeQueryString(req.URL.Query())
	if strings.Contains(got, "abc") {
		t.Fatalf("expected token to be redacted, got: %s", got)
	}
	if !strings.Contains(got, "name=alice") {
		t.Fatalf("expected non-sensitive query params preserved, got: %s", got)
	}
}

func TestRequestLoggerMiddleware_LogsEventsWithRequestID(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")
	t.Setenv("LOG_SUPPRESS_HEALTH_METRICS", "false")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelDebug)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		DebugLogBodies:           true,
		LogSuccessSampleEvery:    1,
		LogSuppressHealthMetrics: false,
	}))

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/entities?name=alice",
		strings.NewReader(`{"password":"secret","x":"y"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	logOut := buf.String()
	if strings.Contains(logOut, "http.request.started") {
		t.Fatalf("did not expect started event (redundant with completed), got %s", logOut)
	}
	if !strings.Contains(logOut, "http.request.completed") {
		t.Fatalf("expected completed event in logs, got %s", logOut)
	}
	if !strings.Contains(logOut, "request_id") {
		t.Fatalf("expected request_id in logs, got %s", logOut)
	}
	if !strings.Contains(logOut, "status_family") {
		t.Fatalf("expected status_family in logs, got %s", logOut)
	}
}

func TestParseErrorEnvelope(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantNil  bool
		wantCode string
		wantMsg  string
	}{
		{
			"valid envelope",
			`{"error":{"code":"bad_request","message":"invalid payload","error_code":400}}`,
			false,
			"bad_request",
			"invalid payload",
		},
		{
			"with details",
			`{"error":{"code":"validation_error","message":"field required","error_code":422,"details":{"field":"name"}}}`,
			false,
			"validation_error",
			"field required",
		},
		{"empty body", "{}", true, "", ""},
		{"missing error", `{"data":{}}`, true, "", ""},
		{"invalid JSON", `{invalid`, true, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := logging.ExtractErrorFromJSON([]byte(tt.body))
			if tt.wantNil {
				if env != nil {
					t.Fatalf("expected nil, got %+v", env)
				}
				return
			}
			if env == nil {
				t.Fatalf("expected envelope, got nil")
			}
			if env.Code != tt.wantCode {
				t.Errorf("code: got %q, want %q", env.Code, tt.wantCode)
			}
			if env.Message != tt.wantMsg {
				t.Errorf("message: got %q, want %q", env.Message, tt.wantMsg)
			}
			if len(env.Fields) == 0 {
				t.Errorf("expected parsed error fields to be present, got empty map")
			}
		})
	}
}

func TestRequestLoggerMiddleware_4xxEnrichedLogs(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")
	t.Setenv("LOG_SUPPRESS_HEALTH_METRICS", "false")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Problem{
			Code:      "bad_request",
			Detail:    "entity_name is required",
			Error:     "entity_name is required",
			ErrorCode: 400,
		})
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery:    1,
		LogSuppressHealthMetrics: false,
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product/filter", strings.NewReader(`{"filters":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["event"] != "http.request.completed" {
		t.Fatalf("expected completed event, got %v", payload)
	}
	for _, key := range []string{"status_family", "path", "failure_location", "error_type", "error_message", "error_code", "error_fields"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("missing enriched key %q in 4xx log: %v", key, payload)
		}
	}
	if v, ok := payload["status"].(float64); ok && int(v) != 400 {
		t.Errorf("expected status 400, got %v", v)
	}
	if v, ok := payload["error_type"].(string); ok && v != "bad_request" {
		t.Errorf("expected error_type bad_request, got %q", v)
	}
}

func TestRequestLoggerMiddleware_5xxEnrichedLogs(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")
	t.Setenv("LOG_SUPPRESS_HEALTH_METRICS", "false")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(Problem{
			Code:      "internal_error",
			Detail:    "database connection failed",
			Error:     "database connection failed",
			ErrorCode: 5001,
		})
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery:    1,
		LogSuppressHealthMetrics: false,
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["event"] != "http.request.completed" {
		t.Fatalf("expected completed event, got %v", payload)
	}
	for _, key := range []string{"status_family", "path", "failure_location", "error_type", "error_message", "error_code", "error_fields"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("missing enriched key %q in 5xx log: %v", key, payload)
		}
	}
	if v, ok := payload["status"].(float64); ok && int(v) != 500 {
		t.Errorf("expected status 500, got %v", v)
	}
	if v, ok := payload["error_type"].(string); ok && v != "internal_error" {
		t.Errorf("expected error_type internal_error, got %q", v)
	}
}

func TestRequestLoggerMiddleware_5xxLogsEveryRequest(t *testing.T) {
	logging.ConfigureErrorLogBurstEvery(10)
	t.Cleanup(func() { logging.ConfigureErrorLogBurstEvery(1) })

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery:    1,
		LogSuppressHealthMetrics: false,
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	const nReq = 12
	for i := 0; i < nReq; i++ {
		rec := httptest.NewRecorder()
		stack.ServeHTTP(rec, req)
	}
	got := strings.Count(buf.String(), `"http_outcome":"5xx"`)
	if got != nReq {
		t.Fatalf(
			"expected %d 5xx completion logs when LOG_ERROR_BURST_EVERY=10 (5xx must not be sampled), got %d: %s",
			nReq,
			got,
			buf.String(),
		)
	}
}

func TestRequestLoggerMiddleware_499ClientAbortedLogsAtInfo(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(499)
		_ = json.NewEncoder(w).Encode(Problem{
			Code:      "bad_request",
			Detail:    "request_canceled",
			Error:     "request_canceled",
			ErrorCode: 9004,
		})
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery: 1,
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/entities/Product/filter", strings.NewReader(`{"filters":{}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["event"] != "http.request.completed" {
		t.Fatalf("expected completed event, got %v", payload)
	}
	if got, _ := payload["severity"].(string); got != "info" {
		t.Fatalf("expected severity=info for 499 request_canceled, got %q (%v)", got, payload)
	}
	if got, _ := payload["error_message"].(string); got != "request_canceled" {
		t.Fatalf("expected error_message=request_canceled, got %q", got)
	}
}

func TestRequestLoggerMiddleware_2xxEmbeddedErrorEnrichedLogs(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		platformhttpRespondJSONSemanticErr(w)
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery:    1,
		LogSuppressHealthMetrics: false,
	}))

	req := httptest.NewRequest(http.MethodPost, "/functions/testFn", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["event"] != "http.request.completed" {
		t.Fatalf("expected completed event, got buf=%s", buf.String())
	}
	summary, ok := payload["embedded_error_summary"].(string)
	if !ok || summary == "" {
		t.Fatalf("expected embedded_error_summary, got %#v (%v)", payload["embedded_error_summary"], payload)
	}
	if strings.Contains(summary, "nope-with-ctx") == false {
		t.Fatalf("unexpected summary %q", summary)
	}
	if !strings.Contains(summary, "context.message=") {
		t.Fatalf("expected context.message hint in summary, got %q", summary)
	}
	if got, _ := payload["http_outcome"].(string); got != "2xx_embedded_error" {
		t.Fatalf("expected http_outcome=2xx_embedded_error, got %q (%v)", got, payload["http_outcome"])
	}
}

// platform-style JSON as returned by RespondJSON(success path), with in-body failure + context hint.
func platformhttpRespondJSONSemanticErr(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	_ = enc.Encode(Response{
		Data: map[string]any{
			"success": false,
			"error":   "nope-with-ctx",
			"context": map[string]any{"message": "supplier lookup failed"},
		},
	})
}

func TestRequestLoggerMiddleware_2xxMinimalLogs(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery: 1,
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	// 2xx should NOT have failure-specific fields
	if _, ok := payload["error_type"]; ok {
		t.Errorf("2xx log should not have error_type: %v", payload)
	}
	if _, ok := payload["error_message"]; ok {
		t.Errorf("2xx log should not have error_message: %v", payload)
	}
	if _, ok := payload["failure_location"]; ok {
		t.Errorf("2xx log should not have failure_location: %v", payload)
	}
	if _, ok := payload["status_family"]; !ok {
		t.Errorf("2xx log should have status_family: %v", payload)
	}
	if _, ok := payload["path"]; !ok {
		t.Errorf("2xx log should include path: %v", payload)
	}
}

// Whoever reads the log must not be able to use the address it names.
func TestRequestLogHidesSecretsInAddresses(t *testing.T) {
	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return RequestLoggerMiddleware(next, RequestLoggerConfig{LogSuccessSampleEvery: 1})
	})
	router.Post("/stop-emails/{secret}", func(http.ResponseWriter, *http.Request) {})
	router.Get("/orders/{id}", func(http.ResponseWriter, *http.Request) {})
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/stop-emails/s3cr3tvalue", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/orders/order-7", nil))
	if out := buf.String(); strings.Contains(out, "s3cr3tvalue") || !strings.Contains(out, "/stop-emails/[redacted]") || !strings.Contains(out, "/orders/order-7") {
		t.Fatalf("log = %s", out)
	}
}

func TestRequestLoggerMiddleware_UsesFinalIdentityFromContextExtras(t *testing.T) {
	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logging.SetRequestLogIdentity(r.Context(), "tenant-x", "company-x", "user-x")
		w.WriteHeader(http.StatusOK)
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery: 1,
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var payload map[string]any
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["tenant_id"] != "tenant-x" || payload["company_id"] != "company-x" || payload["user_id"] != "user-x" {
		t.Fatalf("expected tenant/company/user from final context extras, got %v", payload)
	}
}

func TestRequestLoggerMiddleware_SkipsLargeResponseCaptureForSuccess(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")

	var buf bytes.Buffer
	setupTestJSONSlog(t, &buf, slog.LevelInfo)

	largeBody := strings.Repeat("x", maxResponseBodyCapture+2048)
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(largeBody))
	})
	stack := chimw.RequestID(RequestLoggerMiddleware(base, RequestLoggerConfig{
		LogSuccessSampleEvery: 1,
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
	rec := httptest.NewRecorder()
	stack.ServeHTTP(rec, req)

	var payload map[string]any
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	for _, line := range lines {
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == "http.request.completed" {
			break
		}
	}
	if payload["event"] != "http.request.completed" {
		t.Fatalf("expected completed event, got %v", payload)
	}
	if _, exists := payload["response_capture_truncated"]; exists {
		t.Fatalf(
			"did not expect response_capture_truncated for successful responses, got %v",
			payload["response_capture_truncated"],
		)
	}
	if _, exists := payload["response_capture_bytes"]; exists {
		t.Fatalf(
			"did not expect response_capture_bytes for successful responses, got %v",
			payload["response_capture_bytes"],
		)
	}
	if responseBytes, ok := payload["response_size_bytes"].(float64); !ok || int(responseBytes) != len(largeBody) {
		t.Fatalf("expected response_size_bytes=%d, got %v", len(largeBody), payload["response_size_bytes"])
	}
}

func TestRequestIdentityAttrs_PrefersRequestExtrasThenFallsBackToContext(t *testing.T) {
	ctxWithExtras := logging.WithRequestLogExtras(context.Background(), &logging.LogExtras{})
	logging.SetRequestLogIdentity(ctxWithExtras, "tenant-extra", "company-extra", "user-extra")
	fallback := logging.WithUserID(logging.WithCompanyID(logging.WithTenantID(context.Background(), "tenant-fallback"), "company-fallback"), "user-fallback")

	attrs := requestIdentityAttrs(ctxWithExtras, fallback)
	got := make(map[string]string, len(attrs))
	for _, attr := range attrs {
		got[attr.Key] = attr.Value.String()
	}
	if got["tenant_id"] != "tenant-extra" || got["company_id"] != "company-extra" || got["user_id"] != "user-extra" {
		t.Fatalf("unexpected attrs from request extras: %v", got)
	}

	attrs = requestIdentityAttrs(context.Background(), fallback)
	got = make(map[string]string, len(attrs))
	for _, attr := range attrs {
		got[attr.Key] = attr.Value.String()
	}
	if got["tenant_id"] != "tenant-fallback" || got["company_id"] != "company-fallback" || got["user_id"] != "user-fallback" {
		t.Fatalf("unexpected attrs from fallback context: %v", got)
	}
}
