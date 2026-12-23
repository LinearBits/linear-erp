package observability

import (
	"context"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestInitErrorTracker_EmptyDSN(t *testing.T) {
	shutdown, err := InitErrorTracker(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := logging.RootContext("t", "obs")
	if err := shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestReportError_Nil(t *testing.T) {
	ReportError(context.Background(), nil, nil)
}

func TestFlushErrorTracker(t *testing.T) {
	_ = FlushErrorTracker(0)
	_ = FlushErrorTracker(time.Millisecond)
}

func TestInitErrorTracker_ConfiguresAndFlushesLifecycle(t *testing.T) {
	previousInit := sentryInit
	previousFlush := sentryFlush
	previousActive := sentryActive.Load()
	previousLogs := sentryLogsEnabled.Load()
	restoredPanicCalls := 0
	restoreOriginalReporter := logging.ConfigurePanicReporter(func(context.Context, any, map[string]string) {
		restoredPanicCalls++
	})
	t.Cleanup(func() {
		sentryInit = previousInit
		sentryFlush = previousFlush
		sentryActive.Store(previousActive)
		sentryLogsEnabled.Store(previousLogs)
		restoreOriginalReporter()
	})

	var options sentry.ClientOptions
	sentryInit = func(got sentry.ClientOptions) error {
		options = got
		return nil
	}
	flushCalls := 0
	sentryFlush = func(context.Context) bool {
		flushCalls++
		return true
	}
	t.Setenv("BUILD_SHA", "")
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "railway-sha")

	shutdown, err := InitErrorTracker(config.Config{
		AppName:                "linear-erp-backend",
		AppEnv:                 "production",
		SentryDSN:              "https://public@example.com/1",
		SentryEnableLogs:       true,
		SentryLogLevel:         "warn",
		SentryErrorSampleRate:  1,
		SentryTracesSampleRate: 0.1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if options.Release != "railway-sha" || options.Environment != "production" {
		t.Fatalf("unexpected release metadata: release=%q environment=%q", options.Release, options.Environment)
	}
	if options.DisableLogs || !options.EnableTracing || !options.AttachStacktrace || options.SendDefaultPII { //nolint:staticcheck // SA1019: verifies the SDK option remains disabled
		t.Fatalf("unexpected Sentry lifecycle options: %#v", options)
	}
	if options.BeforeSend == nil || options.BeforeSendLog == nil || options.BeforeSendTransaction == nil || options.BeforeBreadcrumb == nil {
		t.Fatal("privacy callbacks were not configured")
	}
	if !sentryActive.Load() || !sentryLogsEnabled.Load() {
		t.Fatal("Sentry lifecycle was not activated")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown flush: %v", err)
	}
	if sentryActive.Load() || sentryLogsEnabled.Load() {
		t.Fatal("Sentry lifecycle remained active after shutdown")
	}
	if flushCalls != 1 {
		t.Fatalf("Sentry flush calls = %d, want 1", flushCalls)
	}
	logging.LogPanic(context.Background(), "post-shutdown.worker", "boom")
	if restoredPanicCalls != 1 {
		t.Fatalf("previous panic reporter was not restored, calls=%d", restoredPanicCalls)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("idempotent shutdown: %v", err)
	}
	if flushCalls != 1 {
		t.Fatalf("idempotent shutdown flushed %d times", flushCalls)
	}
}
