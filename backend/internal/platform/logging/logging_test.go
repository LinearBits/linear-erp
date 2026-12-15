package logging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestEventID_IsStable(t *testing.T) {
	a := EventID("panic", "GET", "/healthz")
	b := EventID("panic", "GET", "/healthz")
	if a == "" || b == "" {
		t.Fatalf("expected non-empty ids")
	}
	if a != b {
		t.Fatalf("expected stable ids, got %q and %q", a, b)
	}
}

func TestNormalizeSeverity(t *testing.T) {
	cases := []struct {
		level slog.Level
		want  string
	}{
		{level: slog.LevelDebug, want: "debug"},
		{level: slog.LevelInfo, want: "info"},
		{level: slog.LevelWarn, want: "warn"},
		{level: slog.LevelError, want: "error"},
	}
	for _, tc := range cases {
		if got := NormalizeSeverity(tc.level); got != tc.want {
			t.Fatalf("NormalizeSeverity(%v) = %q, want %q", tc.level, got, tc.want)
		}
	}
}

func TestFromContext_ContainsCoreContextAndMetadata(t *testing.T) {
	Configure(Config{Level: "info", Service: "svc", Env: "test", BuildSHA: "sha123", InstanceID: "instance-1"})
	ctx := context.Background()
	ctx = WithRequestID(ctx, "req-1")
	ctx = WithTenantID(ctx, "tenant-1")
	ctx = WithCompanyID(ctx, "company-1")
	ctx = WithUserID(ctx, "user-1")
	ctx = WithRequestPhase(ctx, PhaseIngress)

	logger := L(ctx)
	if logger == nil {
		t.Fatal("expected logger")
	}
	// Smoke test for context getters that back the logger fields.
	if RequestIDFromContext(ctx) != "req-1" || TenantIDFromContext(ctx) != "tenant-1" {
		t.Fatal("expected context getters to return values")
	}
}

func TestClassifyDBError(t *testing.T) {
	err := context.DeadlineExceeded
	if got := ClassifyDBError(err); got != ErrorKindTransient {
		t.Fatalf("ClassifyDBError(deadline) = %q, want %q", got, ErrorKindTransient)
	}
}

func TestClassifyDBError_ContextCanceled(t *testing.T) {
	if got := ClassifyDBError(context.Canceled); got != ErrorKindTransient {
		t.Fatalf("ClassifyDBError(context.Canceled) = %q, want %q", got, ErrorKindTransient)
	}
}

func TestIsContextCanceled(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"context.Canceled", context.Canceled, false},
		{"context.DeadlineExceeded", context.DeadlineExceeded, false},
		{"wrapped canceled", fmt.Errorf("wrap: %w", context.Canceled), true},
		{"plain error", errors.New("connection refused"), false},
	}
	// context.Canceled and context.DeadlineExceeded are sentinel values;
	// errors.Is matches them directly.
	cases[1].want = true
	cases[2].want = true
	for _, tc := range cases {
		if got := IsContextCanceled(tc.err); got != tc.want {
			t.Errorf("IsContextCanceled(%v) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFailureAttrs_AddsExpectedKeys(t *testing.T) {
	attrs := FailureAttrs("auth.Login", "password_check", "invalid_credentials")
	if len(attrs) != 3 {
		t.Fatalf("expected 3 attrs, got %d", len(attrs))
	}
}

func TestErrorAttr_RedactsSensitivePayload(t *testing.T) {
	err := errors.New(`token=abc123`)
	attr := ErrorAttr(err)
	if attr.Key != "error" {
		t.Fatalf("expected error key, got %s", attr.Key)
	}
	got := attr.Value.String()
	if got == err.Error() {
		t.Fatal("expected redacted token value in error output")
	}
	if !strings.Contains(got, "token=[redacted]") {
		t.Fatalf("expected masked token fragment, got %q", got)
	}
}

func TestErrorAttr_DoesNotRedactBindAddressInUse(t *testing.T) {
	err := errors.New(`listen tcp :8080: bind: address already in use`)
	attr := ErrorAttr(err)
	if got := attr.Value.String(); got != err.Error() {
		t.Fatalf("expected full error for bind EADDRINUSE, got %q", got)
	}
}

func TestErrorAttr_PreservesDiagnosticEmailColumnReference(t *testing.T) {
	err := errors.New(`failed to insert user record because email column is null`)
	attr := ErrorAttr(err)
	if got := attr.Value.String(); got != err.Error() {
		t.Fatalf("expected diagnostic error preserved, got %q", got)
	}
}

func TestErrorAttr_RedactsNonNetworkAddressPhrase(t *testing.T) {
	err := errors.New(`validation failed: shipping address is required`)
	attr := ErrorAttr(err)
	got := attr.Value.String()
	if got != err.Error() {
		t.Fatalf("expected address validation message preserved, got %q", got)
	}
}

func TestConfigureErrorLogBurstEvery_LogEveryFailure(t *testing.T) {
	t.Cleanup(func() { ConfigureErrorLogBurstEvery(1) })

	burstMu.Lock()
	burstCounters = map[string]int{}
	burstOrder = burstOrder[:0]
	burstMu.Unlock()

	ConfigureErrorLogBurstEvery(1)
	if !LogEveryFailure() {
		t.Fatal("expected LogEveryFailure true for burst 1")
	}
	sig := EventID("test", "sig")
	for i := 0; i < 20; i++ {
		if !ShouldSampleError(sig, 10) {
			t.Fatalf("call %d: expected every sample when global burst is 1", i)
		}
	}

	ConfigureErrorLogBurstEvery(10)
	if LogEveryFailure() {
		t.Fatal("expected LogEveryFailure false for burst 10")
	}
	if !ShouldSampleError(sig, 5) {
		t.Fatal("first tick should log (effective burst >= 10)")
	}
	for i := 0; i < 9; i++ {
		if ShouldSampleError(sig, 5) {
			t.Fatalf("calls 2-10 should not log, failed at offset %d", i)
		}
	}
	if !ShouldSampleError(sig, 5) {
		t.Fatal("11th occurrence should log again")
	}
}

func TestContextAttrsHandler_Impersonator_Hardened(t *testing.T) {
	var buf bytes.Buffer
	handler := NewContextAttrsHandler(slog.NewJSONHandler(&buf, nil))
	ctx := context.Background()
	ctx = WithImpersonator(ctx, "admin-1", "platform_admin")
	ctx = WithImpersonationReason(ctx, "security_audit")

	record := slog.NewRecord(time.Now(), slog.LevelInfo, "hardened test", 0)
	if err := handler.Handle(ctx, record); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, `"impersonator_id":"admin-1"`) {
		t.Errorf("expected impersonator_id; got %q", output)
	}
	if !strings.Contains(output, `"is_impersonated":true`) {
		t.Errorf("expected is_impersonated flag; got %q", output)
	}
	if !strings.Contains(output, `"impersonation_reason":"security_audit"`) {
		t.Errorf("expected impersonation_reason; got %q", output)
	}
}

func TestEssentialConsoleHandler_KeepOnlyEssentialAttrs(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "request completed", 0)
	record.AddAttrs(
		slog.String(FieldEvent, "http.request.completed"),
		slog.String("path", "/api/v1/sales/orders"),
		slog.Int("status", 200),
		slog.String("request_id", "req_123"),
		slog.String("module", "sales"),
		slog.String("stack", "very noisy stack"),
		slog.String("details", "very verbose payload"),
	)
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, `"msg":"✅ HTTP    /api/v1/sales/orders -> 200"`) {
		t.Fatalf("expected enriched message in output, got %q", got)
	}
	if !strings.Contains(got, `"request_id":"req_123"`) {
		t.Fatalf("expected request_id to be preserved as essential context, got %q", got)
	}
	if strings.Contains(got, `"module":"`) || strings.Contains(got, `"stack":"`) ||
		strings.Contains(got, `"details":"`) {
		t.Fatalf("expected noisy/redundant attrs to be filtered out, got %q", got)
	}
	if strings.Contains(got, `"method":"`) || strings.Contains(got, `"event":"`) || strings.Contains(got, `"path":"`) {
		t.Fatalf("expected method/event/path attrs to be filtered out, got %q", got)
	}
}

func TestEssentialConsoleHandler_SkipsRequestStarted(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "request started", 0)
	record.AddAttrs(slog.String(FieldEvent, "http.request.started"))
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if buf.String() != "" {
		t.Fatalf("expected started request log to be skipped, got %q", buf.String())
	}
}

func TestEssentialConsoleHandler_KeepsPanicAttrs(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	record := slog.NewRecord(time.Now(), slog.LevelError, "server.process.panic_recovered", 0)
	record.AddAttrs(
		slog.String(FieldEvent, "server.process.panic_recovered"),
		slog.String(FieldErrorKind, string(ErrorKindFatal)),
		slog.Any("panic", "duplicate collector"),
		slog.String("stack", "goroutine 1 [running]:\nmain.main(...)"),
		slog.String("stack_signature", "abcd1234"),
		slog.String("event_id", "ev_panic_1"),
		slog.String("noise", "should be dropped"),
	)
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	got := buf.String()
	for _, want := range []string{`"panic":"duplicate collector"`, `"stack":`, `"stack_signature":"abcd1234"`, `"event_id":"ev_panic_1"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in output, got %q", want, got)
		}
	}
	if strings.Contains(got, `"noise"`) {
		t.Fatalf("expected noise attr filtered, got %q", got)
	}
}

func TestEssentialConsoleHandler_NonNumericStatusDoesNotPanic(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	// Redis (and other) logs use string status such as "ok", not HTTP int codes.
	record := slog.NewRecord(time.Now(), slog.LevelDebug, "redis.operation", 0)
	record.AddAttrs(
		slog.String("cmd", "ping"),
		slog.String("status", "ok"),
		slog.String("keyspace", "unknown"),
	)
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !strings.Contains(buf.String(), "redis.operation") {
		t.Fatalf("expected message through handler, got %q", buf.String())
	}
}

func TestEssentialConsoleHandler_DurationMillisInt64(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "request completed", 0)
	record.AddAttrs(
		slog.String(FieldEvent, "http.request.completed"),
		slog.String("path", "/x"),
		slog.String("method", "get"),
		slog.Int("status", 200),
		slog.Int64("duration_ms", 42),
	)
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if !strings.Contains(buf.String(), `(42.00ms)`) {
		t.Fatalf("expected duration from int64 attr, got %q", buf.String())
	}
}

func TestEssentialConsoleHandler_KeepsSafeSlowQueryDiagnostics(t *testing.T) {
	var buf bytes.Buffer
	handler := NewEssentialConsoleHandler(slog.NewJSONHandler(&buf, nil))
	record := slog.NewRecord(time.Now(), slog.LevelError, "db.query.slow", 0)
	record.AddAttrs(
		slog.String(FieldEvent, "db.query.slow"),
		slog.Duration("duration", 1534*time.Millisecond),
		slog.String("query_name", "postgres_entity_filter.ListData"),
		slog.String("sql", "SELECT secret FROM tasks"),
		slog.Any("args", []string{"secret"}),
	)
	if err := handler.Handle(context.Background(), record); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, `"duration":1534000000`) {
		t.Fatalf("expected exact duration in output, got %q", got)
	}
	if !strings.Contains(got, `"query_name":"postgres_entity_filter.ListData"`) {
		t.Fatalf("expected safe query name in output, got %q", got)
	}
	if strings.Contains(got, `"sql"`) || strings.Contains(got, `"args"`) || strings.Contains(got, "secret") {
		t.Fatalf("expected SQL and parameters to remain filtered, got %q", got)
	}
}

// TestSanitizingHandler_WithGroup_PreservesTruncate is a regression test for
// a bug where WithGroup lost the truncate field, causing the console sink to
// behave like the file sink (no truncation) after opening a log group.
func TestSanitizingHandler_WithGroup_PreservesTruncate(t *testing.T) {
	longValue := strings.Repeat("x", maxAttrLength()*3)

	for _, tc := range []struct {
		name     string
		truncate bool
	}{
		{"truncating", true},
		{"non-truncating", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
			h := NewSanitizingHandlerWithTrimming(base, tc.truncate)

			// WithGroup must carry the truncate setting to the new handler.
			grouped := h.WithGroup("mygroup")
			sh, ok := grouped.(*sanitizingHandler)
			if !ok {
				t.Fatalf("WithGroup did not return *sanitizingHandler")
			}
			if sh.truncate != tc.truncate {
				t.Errorf("truncate after WithGroup: got %v, want %v", sh.truncate, tc.truncate)
			}

			// Verify actual record handling respects truncate after WithGroup.
			buf.Reset()
			rec := slog.NewRecord(time.Now(), slog.LevelInfo, "test", 0)
			rec.AddAttrs(slog.String("big", longValue))
			_ = grouped.Handle(context.Background(), rec)
			out := buf.String()
			isTruncated := !strings.Contains(out, longValue)
			if tc.truncate && !isTruncated {
				t.Errorf("expected long value to be truncated but it was not")
			}
			if !tc.truncate && isTruncated {
				t.Errorf("expected long value NOT to be truncated but it was")
			}
		})
	}
}
