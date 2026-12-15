package observability

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestCapturePostHogEventInactiveDoesNotLog(t *testing.T) {
	cleanupPostHogTestState(t)
	var buf bytes.Buffer
	capturePostHogTestLogger(t, &buf, slog.LevelDebug)

	posthogActive.Store(false)
	CapturePostHogEvent(context.Background(), "server", "plugin_boot_loaded", map[string]any{"plugin_id": "x"})

	if strings.Contains(buf.String(), "observability.posthog.capture") {
		t.Fatalf("inactive PostHog capture logged diagnostic: %s", buf.String())
	}
}

func TestCapturePostHogEventEnabledCaptureLogIsDebug(t *testing.T) {
	cleanupPostHogTestState(t)
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	t.Setenv("POSTHOG_API_KEY", "test-key")
	t.Setenv("POSTHOG_HOST", ts.URL)
	resetPostHogConfigForTest()

	var buf bytes.Buffer
	capturePostHogTestLogger(t, &buf, slog.LevelInfo)
	posthogActive.Store(true)

	CapturePostHogEvent(context.Background(), "server", "plugin_boot_loaded", map[string]any{"plugin_count": 1})

	if requests.Load() != 1 {
		t.Fatalf("expected one PostHog request, got %d", requests.Load())
	}
	if strings.Contains(buf.String(), "observability.posthog.capture") {
		t.Fatalf("capture diagnostic should not be info-level output: %s", buf.String())
	}
}

func capturePostHogTestLogger(t *testing.T, buf *bytes.Buffer, level slog.Level) {
	t.Helper()
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextAttrsHandler(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: level}))))
	t.Cleanup(func() { slog.SetDefault(prev) })
}

func cleanupPostHogTestState(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		posthogActive.Store(false)
		resetPostHogConfigForTest()
	})
}

func resetPostHogConfigForTest() {
	posthogCfgOnce = sync.Once{}
	posthogCfg = posthogConfig{}
}
