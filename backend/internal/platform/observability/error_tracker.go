package observability

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var (
	sentryActive      atomic.Bool
	sentryLogsEnabled atomic.Bool
	sentryInit        = sentry.Init
	sentryFlush       = func(ctx context.Context) bool { return sentry.CurrentHub().FlushWithContext(ctx) }
)

// InitErrorTracker configures optional outbound error reporting (Sentry when SENTRY_DSN is set).
// Structured application logs remain owned by callers so reporting never duplicates them.
func InitErrorTracker(cfg config.Config) (func(context.Context) error, error) {
	ctx := logging.RootContext("observability", "error_tracker")
	dsn := strings.TrimSpace(cfg.SentryDSN)
	if dsn == "" {
		sentryActive.Store(false)
		sentryLogsEnabled.Store(false)
		logging.ConfigurePanicReporter(nil)
		logging.InfraEvent(ctx, slog.LevelInfo, "observability.error_tracker.disabled")
		return func(context.Context) error { return nil }, nil
	}

	env := strings.TrimSpace(cfg.SentryEnvironment)
	if env == "" {
		env = string(cfg.AppEnv)
	}
	release := buildinfo.CommitSHA()
	serverName := strings.TrimSpace(os.Getenv("INSTANCE_ID"))
	if serverName == "" {
		serverName = strings.TrimSpace(os.Getenv("RAILWAY_REPLICA_ID"))
	}
	traceRate := cfg.SentryTracesSampleRate
	errorRate := cfg.SentryErrorSampleRate

	if err := sentryInit(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      env,
		Release:          release,
		ServerName:       serverName,
		SampleRate:       errorRate,
		EnableTracing:    traceRate > 0,
		TracesSampleRate: traceRate,
		DisableLogs:      !cfg.SentryEnableLogs,
		AttachStacktrace: true,
		//nolint:staticcheck // SA1019: intentional; non-nil DataCollection defaults HTTPBodies on.
		SendDefaultPII: false,
		MaxBreadcrumbs: 100,
		MaxErrorDepth:  10,
		// The telemetry buffer's scheduler takes an event off its ring buffer
		// before handing it to the transport; a Flush in that window finds
		// neither and returns, losing the event at shutdown. The classic
		// transport queues each event when it is captured, so Flush waits for it.
		DisableTelemetryBuffer: true,
		Tags:                   map[string]string{"service": cfg.AppName},
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			if errorRate <= 0 {
				return nil
			}
			return sanitizeSentryEvent(event)
		},
		BeforeSendTransaction: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			return sanitizeSentryEvent(event)
		},
		BeforeSendLog: sanitizeSentryLog,
		BeforeBreadcrumb: func(breadcrumb *sentry.Breadcrumb, _ *sentry.BreadcrumbHint) *sentry.Breadcrumb {
			return sanitizeSentryBreadcrumb(breadcrumb)
		},
	}); err != nil {
		sentryActive.Store(false)
		sentryLogsEnabled.Store(false)
		logging.ConfigurePanicReporter(nil)
		return nil, fmt.Errorf("sentry init: %w", err)
	}

	sentryActive.Store(true)
	sentryLogsEnabled.Store(cfg.SentryEnableLogs)
	restorePanicReporter := logging.ConfigurePanicReporter(ReportPanic)
	logging.InfraEvent(
		ctx, slog.LevelInfo, "observability.error_tracker.enabled",
		slog.String("sdk", "sentry"),
		slog.String("environment", env),
		slog.String("release", release),
		slog.Bool("logs_enabled", cfg.SentryEnableLogs),
		slog.Float64("error_sample_rate", errorRate),
		slog.Bool("tracing_enabled", traceRate > 0),
		slog.Float64("trace_sample_rate", traceRate),
	)
	var closeOnce sync.Once
	var closeErr error
	return func(closeCtx context.Context) error {
		closeOnce.Do(func() {
			defer func() {
				restorePanicReporter()
				sentryActive.Store(false)
				sentryLogsEnabled.Store(false)
			}()
			if closeCtx == nil {
				closeCtx = context.Background()
			}
			if _, hasDeadline := closeCtx.Deadline(); !hasDeadline {
				var cancel context.CancelFunc
				closeCtx, cancel = context.WithTimeout(closeCtx, 5*time.Second)
				defer cancel()
			}
			if !sentryFlush(closeCtx) {
				closeErr = fmt.Errorf("sentry flush timed out")
			}
		})
		return closeErr
	}, nil
}

func enrichSentryScope(scope *sentry.Scope, attrs map[string]string, ctx context.Context) {
	for k, v := range attrs {
		if k == "" || v == "" || unsafeSentryField(k) {
			continue
		}
		scope.SetTag(k, privacySafeSentryString(v))
	}
	if rid := strings.TrimSpace(logging.RequestIDFromContext(ctx)); rid != "" {
		scope.SetTag("request_id", rid)
	}
	if m := strings.TrimSpace(logging.ModuleFromContext(ctx)); m != "" {
		scope.SetTag("module", m)
	}
	if op := strings.TrimSpace(logging.OperationFromContext(ctx)); op != "" {
		scope.SetTag("operation", op)
	}
	if tenantID := strings.TrimSpace(logging.TenantIDFromContext(ctx)); tenantID != "" {
		scope.SetTag("tenant_id", tenantID)
	}
	if companyID := strings.TrimSpace(logging.CompanyIDFromContext(ctx)); companyID != "" {
		scope.SetTag("company_id", companyID)
	}
	if userID := strings.TrimSpace(logging.UserIDFromContext(ctx)); userID != "" {
		scope.SetUser(sentry.User{ID: userID})
	}
}

func sentryHubForContext(ctx context.Context) *sentry.Hub {
	if ctx != nil {
		if hub := sentry.GetHubFromContext(ctx); hub != nil {
			return hub.Clone()
		}
	}
	return sentry.CurrentHub().Clone()
}

// ErrorTrackerActive reports whether the process currently owns an initialized tracker.
func ErrorTrackerActive() bool {
	return sentryActive.Load()
}

// ReportPanic reports a recovered panic to Sentry when configured, or to the
// embedding host. The caller owns logging.
func ReportPanic(ctx context.Context, panicValue any, attrs map[string]string) {
	if sentryActive.Load() {
		hub := sentryHubForContext(ctx)
		hub.ConfigureScope(func(scope *sentry.Scope) {
			enrichSentryScope(scope, attrs, ctx)
			scope.SetLevel(sentry.LevelFatal)
		})
		_ = hub.RecoverWithContext(ctx, panicValue)
		return
	}
	reportPanicToHost(ctx, panicValue, attrs)
}

// ReportError reports err to Sentry when configured, or to the embedding host.
// The caller owns logging.
func ReportError(ctx context.Context, err error, attrs map[string]string) {
	if err == nil {
		return
	}
	if sentryActive.Load() {
		hub := sentryHubForContext(ctx)
		hub.ConfigureScope(func(scope *sentry.Scope) {
			enrichSentryScope(scope, attrs, ctx)
		})
		hub.CaptureException(err)
		return
	}
	reportErrorToHost(ctx, err, attrs)
}

// FlushErrorTracker waits briefly for outbound Sentry reports; no-op when Sentry is disabled.
func FlushErrorTracker(timeout time.Duration) bool {
	if !sentryActive.Load() {
		return true
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	return sentry.Flush(timeout)
}
