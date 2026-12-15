package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestRequestLogSchemaSnapshot(t *testing.T) {
	t.Setenv("LOG_SUCCESS_SAMPLE_EVERY", "1")
	var buf bytes.Buffer
	logging.Configure(logging.Config{Level: "info", Service: "test-svc", Env: "test-env", BuildSHA: "unknown", InstanceID: "unknown"})
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(logging.NewTraceHandler(logging.NewContextAttrsHandler(inner))))

	h := chimw.RequestID(RequestLoggerMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}), RequestLoggerConfig{
		LogSuccessSampleEvery: 1,
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/test?tenant=abc", strings.NewReader(`{"x":"y"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 {
		t.Fatalf("expected log lines")
	}
	var foundCompleted bool
	for _, line := range lines {
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			t.Fatalf("invalid json log line: %v", err)
		}
		if payload["event"] == "http.request.completed" {
			foundCompleted = true
			required := []string{"method", "route", "path", "status", "status_family", "duration", "request_id"}
			for _, key := range required {
				if _, ok := payload[key]; !ok {
					t.Fatalf("missing key %q in completed log: %v", key, payload)
				}
			}
		}
	}
	if !foundCompleted {
		t.Fatalf("expected http.request.completed event")
	}
}

func TestMCPLogSchemaSnapshot(t *testing.T) {
	var buf bytes.Buffer
	logging.Configure(logging.Config{Level: "info", Service: "test-svc", Env: "test-env", BuildSHA: "unknown", InstanceID: "unknown"})
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(logging.NewTraceHandler(logging.NewContextAttrsHandler(inner))))

	ctx := logging.WithOperation(logging.WithRequestID(context.Background(), "req-mcp"), "cmd", "mcp")

	benchmarkErr := fmt.Errorf("benchmark error")
	logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.starting")
	logging.InfraEvent(ctx, slog.LevelInfo, "cmd.mcp.database_url_ready", slog.String("database_url", "postgres://..."))
	logging.InfraEvent(ctx, slog.LevelWarn, "cmd.mcp.db_ping_failed", logging.ErrorAttr(benchmarkErr),
		slog.String(logging.FieldFailureLocation, "cmd.mcp.main.connect"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
	)
	logging.InfraEvent(ctx, slog.LevelError, "cmd.mcp.dbpool_parse_failed", logging.ErrorAttr(benchmarkErr),
		slog.String(logging.FieldFailureLocation, "cmd.mcp.main.config"),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
	)
	logging.InfraEvent(ctx, slog.LevelError, "cmd.mcp.response_marshal_failed", logging.ErrorAttr(benchmarkErr),
		slog.String(logging.FieldFailureLocation, "cmd.mcp.protocol.send_response"),
		slog.String("request_method", "resources/list"),
	)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 {
		t.Fatalf("expected log lines from MCP snapshot")
	}

	expected := map[string][]string{
		"cmd.mcp.starting":                {"event", "event_category", "severity", "module", "operation", "request_id"},
		"cmd.mcp.database_url_ready":      {"event", "event_category", "severity", "module", "operation", "request_id", "database_url"},
		"cmd.mcp.db_ping_failed":          {"event", "event_category", "severity", "module", "operation", "request_id", "error", "failure_location", "error_kind"},
		"cmd.mcp.dbpool_parse_failed":     {"event", "event_category", "severity", "module", "operation", "request_id", "error", "failure_location", "error_kind"},
		"cmd.mcp.response_marshal_failed": {"event", "event_category", "severity", "module", "operation", "request_id", "error", "failure_location"},
	}

	found := map[string]struct{}{}
	for _, line := range lines {
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			t.Fatalf("invalid json log line: %v", err)
		}
		evRaw, ok := payload["event"]
		if !ok {
			continue
		}
		ev, ok := evRaw.(string)
		if !ok {
			continue
		}
		required, wants := expected[ev]
		if !wants {
			continue
		}
		for _, key := range required {
			if _, ok := payload[key]; !ok {
				t.Fatalf("missing key %q in event %q: %v", key, ev, payload)
			}
		}
		found[ev] = struct{}{}
	}
	for ev := range expected {
		if _, ok := found[ev]; !ok {
			t.Fatalf("expected event %q in MCP schema snapshot", ev)
		}
	}
}
