package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type sentryEnvelopeRecorder struct {
	mu      sync.Mutex
	payload strings.Builder
}

func (r *sentryEnvelopeRecorder) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	r.mu.Lock()
	_, _ = r.payload.Write(body)
	r.payload.WriteByte('\n')
	r.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (r *sentryEnvelopeRecorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.payload.String()
}

func constructorSentryConfig(serverURL string) platformcfg.Config {
	return platformcfg.Config{
		AppEnv:                "development",
		AppName:               "linear-erp-backend",
		LogLevel:              "error",
		LogConsoleMode:        "silent",
		SentryDSN:             strings.Replace(serverURL, "http://", "http://public@", 1) + "/1",
		SentryEnvironment:     "test",
		SentryErrorSampleRate: 1,
	}
}

func TestNewReportsFailureBeforeTrackerTeardownAndRestoresReporter(t *testing.T) {
	previousLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	previousNewInfra := newApplicationInfra
	t.Cleanup(func() { newApplicationInfra = previousNewInfra })

	restoredPanicCalls := 0
	restoreOriginalReporter := logging.ConfigurePanicReporter(func(context.Context, any, map[string]string) {
		restoredPanicCalls++
	})
	t.Cleanup(restoreOriginalReporter)

	recorder := &sentryEnvelopeRecorder{}
	server := httptest.NewServer(recorder)
	t.Cleanup(server.Close)

	newApplicationInfra = func(ctx context.Context, _ platformcfg.Config) (*Infra, error) {
		logging.LogPanic(ctx, "test.constructor.active_reporter", "worker panic")
		return nil, errors.New("constructor dependency unavailable")
	}
	application, err := New(constructorSentryConfig(server.URL))
	if err == nil {
		t.Fatal("New returned nil error for a constructor dependency failure")
	}
	if application != nil {
		t.Fatal("New returned an application after constructor failure")
	}
	if observability.ErrorTrackerActive() {
		t.Fatal("error tracker remained active after constructor failure")
	}
	payload := recorder.String()
	for _, marker := range []string{"server.process.panic_recovered", "server.boot.constructor_failed"} {
		if !strings.Contains(payload, marker) {
			t.Fatalf("Sentry did not receive %q before teardown: %s", marker, payload)
		}
	}
	if got := strings.Count(payload, `"type":"event"`); got != 2 {
		t.Fatalf("Sentry event count = %d, want 2: %s", got, payload)
	}

	logging.LogPanic(context.Background(), "test.post_constructor_failure", "boom")
	if restoredPanicCalls != 1 {
		t.Fatalf("previous panic reporter was not restored, calls=%d", restoredPanicCalls)
	}
}

func TestNewReportsConstructorPanicBeforeTrackerTeardown(t *testing.T) {
	previousLogger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	previousNewInfra := newApplicationInfra
	t.Cleanup(func() { newApplicationInfra = previousNewInfra })

	recorder := &sentryEnvelopeRecorder{}
	server := httptest.NewServer(recorder)
	t.Cleanup(server.Close)
	newApplicationInfra = func(context.Context, platformcfg.Config) (*Infra, error) {
		panic("constructor panic")
	}

	var panicValue any
	func() {
		defer func() { panicValue = recover() }()
		_, _ = New(constructorSentryConfig(server.URL))
	}()
	if fmt.Sprint(panicValue) != "constructor panic" {
		t.Fatalf("recovered panic = %v, want constructor panic", panicValue)
	}
	if observability.ErrorTrackerActive() {
		t.Fatal("error tracker remained active after constructor panic")
	}
	payload := recorder.String()
	if !strings.Contains(payload, "server.boot.constructor_panic") {
		t.Fatalf("Sentry did not receive the constructor panic before teardown: %s", payload)
	}
	if got := strings.Count(payload, `"type":"event"`); got != 1 {
		t.Fatalf("Sentry event count = %d, want 1: %s", got, payload)
	}
}
