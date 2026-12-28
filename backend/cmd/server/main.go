package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/LinearBits/linear-erp/erp"
	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/buildinfo"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

func main() {
	os.Exit(mainWithExitCode())
}

func mainWithExitCode() (code int) {
	defer func() {
		if r := recover(); r != nil {
			stack := string(debug.Stack())
			if len(stack) > 8*1024 {
				stack = stack[:8*1024] + "...[truncated]"
			}
			ctx := logging.WithOperation(context.Background(), "server", "main")
			sum := sha256.Sum256([]byte(stack))
			stackSig := fmt.Sprintf("%x", sum[:8])
			eventID := logging.EventID("server.panic", fmt.Sprint(r), stackSig)
			logging.InfraEvent(
				ctx, slog.LevelError, "server.process.panic_recovered",
				slog.String("event_id", eventID),
				slog.String("error_kind", string(logging.ErrorKindFatal)),
				slog.Any("panic", r),
				slog.String("stack", stack),
				slog.String("stack_signature", stackSig),
				slog.String("request_id", logging.RequestIDFromContext(ctx)),
				slog.String("module", logging.ModuleFromContext(ctx)),
				slog.String("operation", logging.OperationFromContext(ctx)),
			)
			if observability.ErrorTrackerActive() {
				observability.ReportPanic(ctx, r, map[string]string{
					"event":    "server.process.panic_recovered",
					"event_id": eventID,
				})
				if !observability.FlushErrorTracker(3 * time.Second) {
					logging.InfraEvent(ctx, slog.LevelWarn, "observability.flush_timeout")
				}
			}
			code = 1
		}
	}()
	if err := run(); err != nil {
		ctx := logging.WithOperation(context.Background(), "server", "main")
		if observability.ErrorTrackerActive() {
			observability.ReportError(ctx, err, map[string]string{"event": "server.exit.error"})
			if !observability.FlushErrorTracker(3 * time.Second) {
				logging.InfraEvent(ctx, slog.LevelWarn, "observability.flush_timeout")
			}
		}
		logBootstrapFatal(err)
		return 1
	}
	return 0
}

func logBootstrapFatal(err error) {
	event := "server.exit.error"
	payload := map[string]any{
		"timestamp":      time.Now().UTC().Format(time.RFC3339Nano),
		"severity":       "error",
		"event_category": "infra",
		"event":          event,
		"message":        "startup failed",
		"module":         "server",
		"operation":      "main",
		"error":          err.Error(),
		"service":        os.Getenv("APP_NAME"),
		"env":            os.Getenv("APP_ENV"),
		"build_sha":      buildinfo.CommitSHA(),
		"instance_id":    os.Getenv("INSTANCE_ID"),
	}

	encoded, marshalErr := json.Marshal(payload)
	if marshalErr == nil {
		_, _ = os.Stderr.Write(append(encoded, '\n'))
		return
	}
	fmt.Fprintf(
		os.Stderr,
		`{"timestamp":"%s","severity":"error","event_category":"infra","event":"%s","message":"startup failed","module":"server","operation":"main","error":%q,"marshalling_error":%q}`+"\n",
		time.Now().UTC().Format(time.RFC3339Nano),
		event,
		err,
		marshalErr,
	)
}

func run() error {
	start := time.Now()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.AppEnv == config.EnvTest {
		// test relaxes production checks for in-process test suites only.
		return fmt.Errorf("APP_ENV=test is for automated tests; run the server as development, staging or production")
	}

	ctx := logging.RootContext("server", "main")

	logging.InfraEvent(
		ctx, slog.LevelInfo, "server.bootstrap.config_loaded",
		slog.String("elapsed", time.Since(start).String()),
	)

	// Migrations run in the separate erp-migrate binary as a pre-deploy step
	// before the server starts listening. GOMAXPROCS follows the container CPU
	// quota natively (Go 1.25+ runtime).
	appStart := time.Now()
	portCfg := erp.LoadStandalonePortsConfigFromEnv()
	var (
		application *app.Application
		cleanupERP  = func() {}
	)
	switch {
	case portCfg.CorePlatformURL != "" && portCfg.ServiceJWTSecret != "":
		ports, pErr := erp.NewStandalonePorts(portCfg)
		if pErr != nil {
			return pErr
		}
		application, cleanupERP, err = erp.OpenStandalone(cfg, ports)
		if err != nil {
			return err
		}
	case portCfg.CorePlatformURL != "" || portCfg.ServiceJWTSecret != "":
		return fmt.Errorf("both CORE_API_URL (or CORE_PLATFORM_URL) and INTERNAL_SERVICE_JWT_SECRET must be set together")
	default:
		application, err = app.New(cfg)
		if err != nil {
			return err
		}
	}
	defer cleanupERP()
	logging.InfraEvent(
		ctx, slog.LevelInfo, "server.bootstrap.app_initialized",
		slog.String("elapsed", time.Since(appStart).String()),
		slog.String("total_elapsed", time.Since(start).String()),
	)

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return application.Start(sigCtx)
}
