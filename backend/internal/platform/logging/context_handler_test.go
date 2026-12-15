package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestContextAttrsHandler_addsRequestFields(t *testing.T) {
	prevSN, prevEnv, prevB, prevI := serviceName, environment, buildSHA, instanceID
	t.Cleanup(func() {
		serviceName, environment, buildSHA, instanceID = prevSN, prevEnv, prevB, prevI
	})

	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	h := NewContextAttrsHandler(inner)

	serviceName = "test-svc"
	environment = "test-env"
	buildSHA = "unknown"
	instanceID = "unknown"

	ctx := context.Background()
	ctx = WithRequestID(ctx, "rid-1")
	ctx = WithTenantID(ctx, "t-1")
	ctx = WithModule(ctx, "mod")
	ctx = WithOperationName(ctx, "op")

	l := slog.New(h)
	l.LogAttrs(ctx, slog.LevelInfo, "test.event", slog.String("k", "v"))

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("json: %v", err)
	}
	if m["service"] != "test-svc" || m["env"] != "test-env" {
		t.Fatalf("service/env: %#v", m)
	}
	if m["request_id"] != "rid-1" || m["tenant_id"] != "t-1" {
		t.Fatalf("ids: %#v", m)
	}
	if m["module"] != "mod" || m["operation"] != "op" {
		t.Fatalf("module/op: %#v", m)
	}
	if m["msg"] != "test.event" {
		t.Fatalf("msg: %v", m["msg"])
	}
}

func TestContextAttrsHandler_skipsManualTraceIDWhenOTELPresent(t *testing.T) {
	prevSN, prevEnv, prevB, prevI := serviceName, environment, buildSHA, instanceID
	t.Cleanup(func() {
		serviceName, environment, buildSHA, instanceID = prevSN, prevEnv, prevB, prevI
	})

	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	chain := NewTraceHandler(NewContextAttrsHandler(inner))

	serviceName = "svc"
	environment = "env"
	buildSHA = "unknown"
	instanceID = "unknown"

	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{0x01},
		SpanID:  trace.SpanID{0x02},
		Remote:  false,
	})
	ctx := trace.ContextWithSpanContext(context.Background(), sc)
	ctx = WithTraceID(ctx, "manual-should-not-appear")

	l := slog.New(chain)
	l.LogAttrs(ctx, slog.LevelInfo, "otel.event")

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("json: %v", err)
	}
	wantTrace := sc.TraceID().String()
	if m["trace_id"] != wantTrace {
		t.Fatalf("trace_id want %q got %v", wantTrace, m["trace_id"])
	}
	if strings.Contains(buf.String(), "manual-should-not-appear") {
		t.Fatalf("manual trace_id leaked into output")
	}
}

func TestContextAttrsHandler_manualTraceIDWithoutOTEL(t *testing.T) {
	prevSN, prevEnv, prevB, prevI := serviceName, environment, buildSHA, instanceID
	t.Cleanup(func() {
		serviceName, environment, buildSHA, instanceID = prevSN, prevEnv, prevB, prevI
	})

	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	chain := NewTraceHandler(NewContextAttrsHandler(inner))

	serviceName = "svc"
	environment = "env"
	buildSHA = "unknown"
	instanceID = "unknown"

	ctx := WithTraceID(context.Background(), "manual-only")

	l := slog.New(chain)
	l.LogAttrs(ctx, slog.LevelInfo, "no.span")

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("json: %v", err)
	}
	if m["trace_id"] != "manual-only" {
		t.Fatalf("trace_id: %v", m["trace_id"])
	}
}
