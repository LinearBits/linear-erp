package http

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type sentryReportingHarness struct {
	ctx       context.Context
	logs      bytes.Buffer
	transport *sentry.MockTransport
	sentryLog int
}

func newSentryReportingHarness(t *testing.T) *sentryReportingHarness {
	t.Helper()
	shutdown, err := observability.InitErrorTracker(config.Config{
		AppName:               "linear-erp-backend",
		AppEnv:                "test",
		SentryDSN:             "https://public@example.com/1",
		SentryEnableLogs:      true,
		SentryErrorSampleRate: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	harness := &sentryReportingHarness{transport: &sentry.MockTransport{}}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         "https://public@example.com/1",
		DisableLogs: false,
		Transport:   harness.transport,
		BeforeSendLog: func(*sentry.Log) *sentry.Log {
			harness.sentryLog++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	harness.ctx = sentry.SetHubOnContext(context.Background(), sentry.NewHub(client, sentry.NewScope()))

	previousLogger := slog.Default()
	logger := slog.New(logging.NewFanoutHandler(
		slog.NewJSONHandler(&harness.logs, &slog.HandlerOptions{Level: slog.LevelError}),
		observability.NewSentryLogHandler("error"),
	))
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	return harness
}

func (h *sentryReportingHarness) assertOneLogAndIssue(t *testing.T) {
	t.Helper()
	localLogs := strings.TrimSpace(h.logs.String())
	if localLogs == "" || len(strings.Split(localLogs, "\n")) != 1 {
		t.Fatalf("structured log count was not one: %q", localLogs)
	}
	if h.sentryLog != 1 {
		t.Fatalf("Sentry Log count = %d, want 1", h.sentryLog)
	}
	if got := len(h.transport.Events()); got != 1 {
		t.Fatalf("Sentry Issue event count = %d, want 1", got)
	}
}

func TestRespondErrorReportsOneLogAndOneIssue(t *testing.T) {
	harness := newSentryReportingHarness(t)
	handler := RequestLoggerMiddleware(stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		RespondError(w, r, errors.New("database unavailable"))
	}), RequestLoggerConfig{})
	req := httptest.NewRequest(stdhttp.MethodGet, "/api/orders/123", nil).WithContext(harness.ctx)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	if recorder.Code != stdhttp.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	harness.assertOneLogAndIssue(t)
}

func TestRecoveryMiddlewareReportsOneLogAndOneIssue(t *testing.T) {
	harness := newSentryReportingHarness(t)
	handler := RequestLoggerMiddleware(
		RecoveryMiddleware(stdhttp.HandlerFunc(func(stdhttp.ResponseWriter, *stdhttp.Request) {
			panic("handler panic")
		})),
		RequestLoggerConfig{},
	)
	req := httptest.NewRequest(stdhttp.MethodGet, "/api/orders/123", nil).WithContext(harness.ctx)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	if recorder.Code != stdhttp.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
	harness.assertOneLogAndIssue(t)
}
