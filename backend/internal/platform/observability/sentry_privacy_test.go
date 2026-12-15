package observability

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
)

func TestSanitizeSentryEventRemovesRequestAndIdentityData(t *testing.T) {
	event := &sentry.Event{
		Message: "request failed password=hunter2",
		Tags: map[string]string{
			"route":         "/api/orders/{id}",
			"authorization": "Bearer top-secret",
		},
		Contexts: map[string]sentry.Context{
			"request": {
				"method": "POST",
				"body":   `{"password":"hunter2"}`,
			},
		},
		Request: &sentry.Request{
			URL:         "https://erp.example/api/orders/private",
			Method:      "POST",
			Data:        `{"password":"hunter2"}`,
			QueryString: "token=top-secret",
			Cookies:     "session=top-secret",
			Headers:     map[string]string{"Authorization": "Bearer top-secret"},
		},
		User: sentry.User{
			ID:        "user-123",
			Email:     "person@example.com",
			IPAddress: "203.0.113.9",
		},
	}

	got := sanitizeSentryEvent(event)
	if got.Request.Data != "" || got.Request.QueryString != "" || got.Request.Cookies != "" || got.Request.URL != "" || len(got.Request.Headers) != 0 {
		t.Fatalf("request data was retained: %#v", got.Request)
	}
	if got.User.ID != "user-123" || got.User.Email != "" || got.User.IPAddress != "" {
		t.Fatalf("unexpected user data: %#v", got.User)
	}
	if _, ok := got.Tags["authorization"]; ok {
		t.Fatal("authorization tag was retained")
	}
	if requestContext := got.Contexts["request"]; requestContext["body"] != nil {
		t.Fatalf("request body context was retained: %#v", requestContext)
	}
	if strings.Contains(got.Message, "hunter2") {
		t.Fatalf("message was not redacted: %q", got.Message)
	}
}

func TestSentryLogAttributeBridgeDropsSensitiveFields(t *testing.T) {
	var entry sentry.LogEntry = sentry.NewMockLogEntry()
	entry = addSentryLogAttr(entry, nil, slog.String("route", "/api/orders/{id}"))
	entry = addSentryLogAttr(entry, nil, slog.String("authorization", "Bearer secret"))
	entry = addSentryLogAttr(entry, nil, slog.String("request_body", `{"secret":"value"}`))
	entry = addSentryLogAttr(entry, nil, slog.String("error", "failed token=secret-value"))
	entry = addSentryLogAttr(entry, []string{"http"}, slog.Int("status", 500))

	got := entry.(*sentry.MockLogEntry).Attributes
	if got["route"] != "/api/orders/{id}" || got["http.status"] != int64(500) {
		t.Fatalf("safe attributes missing: %#v", got)
	}
	if _, ok := got["authorization"]; ok {
		t.Fatal("authorization attribute was retained")
	}
	if _, ok := got["request_body"]; ok {
		t.Fatal("request body attribute was retained")
	}
	if value, _ := got["error"].(string); strings.Contains(value, "secret-value") {
		t.Fatalf("error attribute was not redacted: %q", value)
	}
}

func TestSentryLogHandlerEmitsSanitizedWarning(t *testing.T) {
	var captured *sentry.Log
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         "https://public@example.com/1",
		DisableLogs: false,
		BeforeSendLog: func(event *sentry.Log) *sentry.Log {
			captured = sanitizeSentryLog(event)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	ctx := sentry.SetHubOnContext(context.Background(), sentry.NewHub(client, sentry.NewScope()))

	previousActive := sentryActive.Load()
	previousLogs := sentryLogsEnabled.Load()
	sentryActive.Store(true)
	sentryLogsEnabled.Store(true)
	t.Cleanup(func() {
		sentryActive.Store(previousActive)
		sentryLogsEnabled.Store(previousLogs)
	})

	record := slog.NewRecord(time.Now(), slog.LevelWarn, "dependency failed token=top-secret", 0)
	record.AddAttrs(
		slog.String("route", "/api/orders/{id}"),
		slog.String("authorization", "Bearer top-secret"),
	)
	if err := NewSentryLogHandler("warn").Handle(ctx, record); err != nil {
		t.Fatal(err)
	}

	if captured == nil {
		t.Fatal("warning was not emitted to Sentry Logs")
	}
	if strings.Contains(captured.Body, "top-secret") {
		t.Fatalf("log message was not redacted: %q", captured.Body)
	}
	if _, ok := captured.Attributes["authorization"]; ok {
		t.Fatal("authorization log attribute was retained")
	}
	if value := captured.Attributes["route"].AsString(); value != "/api/orders/{id}" {
		t.Fatalf("route attribute = %q", value)
	}
}

func TestSentryLogHandlerSamplesRepeatedInvalidWebSocketAuth(t *testing.T) {
	handler := NewSentryLogHandler("warn").(*sentryLogHandler)
	invalidToken := slog.NewRecord(time.Now(), slog.LevelWarn, "ws.auth.invalid_token", 0)

	for attempt := uint64(1); attempt <= sentryRepeatedWSAuthLogEvery; attempt++ {
		decision := handler.decide(invalidToken)
		wantEmit := attempt == 1 || attempt == sentryRepeatedWSAuthLogEvery
		if decision.emit != wantEmit {
			t.Fatalf("attempt %d emit = %t, want %t", attempt, decision.emit, wantEmit)
		}
		if decision.sampled != wantEmit {
			t.Fatalf("attempt %d sampled = %t, want %t", attempt, decision.sampled, wantEmit)
		}
		if !wantEmit {
			continue
		}
		wantSuppressed := uint64(0)
		if attempt == sentryRepeatedWSAuthLogEvery {
			wantSuppressed = sentryRepeatedWSAuthLogEvery - 2
		}
		if decision.occurrence != attempt || decision.suppressedCount != wantSuppressed {
			t.Fatalf("attempt %d decision = %#v, want occurrence=%d suppressed=%d", attempt, decision, attempt, wantSuppressed)
		}
	}

	serverFailure := slog.NewRecord(time.Now(), slog.LevelError, "ws.auth.invalid_token", 0)
	if decision := handler.decide(serverFailure); !decision.emit || decision.sampled {
		t.Fatalf("error-level authentication failure decision = %#v, want unconditional emit", decision)
	}
}

func TestSentryLogHandlerAddsAggregateEvidenceToSampledWebSocketAuth(t *testing.T) {
	var captured []*sentry.Log
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         "https://public@example.com/1",
		DisableLogs: false,
		BeforeSendLog: func(event *sentry.Log) *sentry.Log {
			captured = append(captured, sanitizeSentryLog(event))
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	ctx := sentry.SetHubOnContext(context.Background(), sentry.NewHub(client, sentry.NewScope()))

	previousActive := sentryActive.Load()
	previousLogs := sentryLogsEnabled.Load()
	sentryActive.Store(true)
	sentryLogsEnabled.Store(true)
	t.Cleanup(func() {
		sentryActive.Store(previousActive)
		sentryLogsEnabled.Store(previousLogs)
	})

	handler := NewSentryLogHandler("warn")
	record := slog.NewRecord(time.Now(), slog.LevelWarn, "ws.auth.invalid_token", 0)
	for attempt := uint64(0); attempt < sentryRepeatedWSAuthLogEvery; attempt++ {
		if err := handler.Handle(ctx, record); err != nil {
			t.Fatal(err)
		}
	}

	if len(captured) != 2 {
		t.Fatalf("captured logs = %d, want 2", len(captured))
	}
	assertSampledLogCounts(t, captured[0], 1, 0)
	assertSampledLogCounts(t, captured[1], sentryRepeatedWSAuthLogEvery, sentryRepeatedWSAuthLogEvery-2)
}

func assertSampledLogCounts(t *testing.T, event *sentry.Log, occurrence, suppressed uint64) {
	t.Helper()
	if got := event.Attributes["sentry.sampling.occurrence"].AsInt64(); got != int64(occurrence) {
		t.Fatalf("occurrence = %d, want %d", got, occurrence)
	}
	if got := event.Attributes["sentry.sampling.suppressed_count"].AsInt64(); got != int64(suppressed) {
		t.Fatalf("suppressed count = %d, want %d", got, suppressed)
	}
}

func TestSentryLogHandlerDropsDuplicateWebSocketUnauthorizedRequest(t *testing.T) {
	handler := NewSentryLogHandler("warn").(*sentryLogHandler)
	requestLog := slog.NewRecord(time.Now(), slog.LevelWarn, "http.request.completed", 0)
	requestLog.AddAttrs(
		slog.String("route", "/api/v1/ws"),
		slog.Int("status", http.StatusUnauthorized),
	)
	if handler.decide(requestLog).emit {
		t.Fatal("duplicate WebSocket 401 request log should not reach Sentry")
	}

	requestLog = slog.NewRecord(time.Now(), slog.LevelWarn, "http.request.completed", 0)
	requestLog.AddAttrs(
		slog.String("route", "/api/v1/orders"),
		slog.Int("status", http.StatusUnauthorized),
	)
	if !handler.decide(requestLog).emit {
		t.Fatal("unrelated 401 request log must reach Sentry")
	}
}

func TestSentryLogHandlerDetectsBoundAndGroupedWebSocketUnauthorizedRequest(t *testing.T) {
	handler := NewSentryLogHandler("warn").
		WithGroup("http").
		WithAttrs([]slog.Attr{
			slog.Group("request", slog.String("route", "/api/v1/ws")),
			slog.Uint64("status", uint64(http.StatusUnauthorized)),
		}).(*sentryLogHandler)
	requestLog := slog.NewRecord(time.Now(), slog.LevelWarn, "http.request.completed", 0)
	if handler.decide(requestLog).emit {
		t.Fatal("handler-bound grouped WebSocket 401 request log should not reach Sentry")
	}

	handler = NewSentryLogHandler("warn").(*sentryLogHandler)
	requestLog = slog.NewRecord(time.Now(), slog.LevelWarn, "http.request.completed", 0)
	requestLog.AddAttrs(slog.Group("http",
		slog.Group("request", slog.String("route", "/api/v1/ws")),
		slog.Int("status", http.StatusUnauthorized),
	))
	if handler.decide(requestLog).emit {
		t.Fatal("record-grouped WebSocket 401 request log should not reach Sentry")
	}
}

func TestSentryHTTPTransactionDoesNotReadOrAttachRequestBody(t *testing.T) {
	transport := &sentry.MockTransport{}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:              "https://public@example.com/1",
		EnableTracing:    true,
		TracesSampleRate: 1,
		Transport:        transport,
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			return sanitizeSentryEvent(event)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	hub := sentry.NewHub(client, sentry.NewScope())
	ctx := sentry.SetHubOnContext(context.Background(), hub)

	previousActive := sentryActive.Load()
	sentryActive.Store(true)
	t.Cleanup(func() { sentryActive.Store(previousActive) })

	body := strings.NewReader(`{"password":"top-secret"}`)
	req := httptest.NewRequest("POST", "https://erp.example/api/orders/123?token=top-secret", body).WithContext(ctx)
	ctx, transaction := StartSentryHTTPTransaction(req.Context(), req)
	UpdateSentryHTTPTransaction(ctx, transaction, req.Method, "/api/orders/{id}")
	sentry.GetHubFromContext(ctx).CaptureException(errors.New("database unavailable"))
	FinishSentryHTTPTransaction(ctx, transaction, req.Method, "/api/orders/{id}", 500)

	events := transport.Events()
	if len(events) < 2 {
		t.Fatalf("expected error and transaction events, got %d", len(events))
	}
	if events[0].Request != nil {
		t.Fatalf("request object was attached to error event: %#v", events[0].Request)
	}
	if events[len(events)-1].Transaction != "POST /api/orders/{id}" {
		t.Fatalf("transaction name = %q", events[len(events)-1].Transaction)
	}
	remaining, readErr := io.ReadAll(req.Body)
	if readErr != nil || !strings.Contains(string(remaining), "top-secret") {
		t.Fatalf("request body was consumed: body=%q err=%v", remaining, readErr)
	}
}
