package observability

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type capturedOTLPRequest struct {
	path        string
	sentryAuth  string
	contentType string
}

func newOTLPTestServer(t *testing.T) (*httptest.Server, <-chan capturedOTLPRequest) {
	t.Helper()
	requests := make(chan capturedOTLPRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- capturedOTLPRequest{
			path:        r.URL.Path,
			sentryAuth:  r.Header.Get("X-Sentry-Auth"),
			contentType: r.Header.Get("Content-Type"),
		}:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server, requests
}

func awaitOTLPRequest(t *testing.T, requests <-chan capturedOTLPRequest) capturedOTLPRequest {
	t.Helper()
	select {
	case request := <-requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for OTLP export")
		return capturedOTLPRequest{}
	}
}

func TestOTLPHTTPExportersPreserveBasePathAndStandardHeaders(t *testing.T) {
	const sentryAuth = "Sentry sentry_version=7, sentry_key=test-public-key"
	t.Setenv(
		"OTEL_EXPORTER_OTLP_HEADERS",
		"x-sentry-auth=Sentry%20sentry_version%3D7%2C%20sentry_key%3Dtest-public-key",
	)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_HEADERS", "")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_HEADERS", "")

	t.Run("traces", func(t *testing.T) {
		server, requests := newOTLPTestServer(t)
		shutdown, err := InitTracer(
			context.Background(),
			"otlp-http-test",
			server.URL+"/collector/base",
			false,
			1,
			"test",
		)
		if err != nil {
			t.Fatalf("InitTracer failed: %v", err)
		}

		_, span := tracer.Start(context.Background(), "test-span")
		span.End()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownCtx); err != nil {
			t.Fatalf("shutdown tracer: %v", err)
		}

		request := awaitOTLPRequest(t, requests)
		if request.path != "/collector/base/v1/traces" {
			t.Fatalf("trace path = %q, want %q", request.path, "/collector/base/v1/traces")
		}
		if request.sentryAuth != sentryAuth {
			t.Fatalf("trace x-sentry-auth = %q, want %q", request.sentryAuth, sentryAuth)
		}
		if request.contentType != "application/x-protobuf" {
			t.Fatalf("trace content type = %q", request.contentType)
		}
	})

	t.Run("logs", func(t *testing.T) {
		server, requests := newOTLPTestServer(t)
		handler, shutdown, err := InitOTLPLogHandler(
			context.Background(),
			"otlp-http-test",
			server.URL+"/collector/base/",
			false,
			"test",
		)
		if err != nil {
			t.Fatalf("InitOTLPLogHandler failed: %v", err)
		}

		slog.New(handler).InfoContext(context.Background(), "test log")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(shutdownCtx); err != nil {
			t.Fatalf("shutdown OTLP logger: %v", err)
		}

		request := awaitOTLPRequest(t, requests)
		if request.path != "/collector/base/v1/logs" {
			t.Fatalf("log path = %q, want %q", request.path, "/collector/base/v1/logs")
		}
		if request.sentryAuth != sentryAuth {
			t.Fatalf("log x-sentry-auth = %q, want %q", request.sentryAuth, sentryAuth)
		}
		if request.contentType != "application/x-protobuf" {
			t.Fatalf("log content type = %q", request.contentType)
		}
	})
}
