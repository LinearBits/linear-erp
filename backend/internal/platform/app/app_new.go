package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/seed"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/platformadmin"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// New constructs an [Application] from the supplied configuration. It
// initializes the database pool (with retry), Redis when REDIS_URL is set
// (fail-closed if that URL cannot be reached), cache
// layer, event bus, JWT auth, all domain-module services, the function
// registry, HTTP router, and background jobs. Returns a ready-to-start
// Application or an error if any critical resource cannot be reached.
// StandaloneOptions supplies optional Core Platform bridges when running
// Linear ERP as an independent server process.
type StandaloneOptions struct {
	SessionResolver          platformhttp.SessionClaimsResolver
	AllowStandaloneAuthPaths bool
	DomainEventHook          func(ctx context.Context, event events.Event)
	WrapHTTPHandler          func(http.Handler) http.Handler
}

func New(cfg platformcfg.Config) (application *Application, err error) {
	return NewWithOptions(cfg, StandaloneOptions{})
}

// NewWithOptions constructs a standalone [Application] with optional Core
// Platform session resolution and domain-event forwarding.
func NewWithOptions(cfg platformcfg.Config, opts StandaloneOptions) (application *Application, err error) {
	errorTrackerClose, errorTrackerErr := observability.InitErrorTracker(cfg)
	if errorTrackerClose == nil {
		errorTrackerClose = func(context.Context) error { return nil }
	}
	errorTrackerOwnedByConstructor := true
	defer func() {
		if !errorTrackerOwnedByConstructor {
			return
		}
		closeCtx, closeCancel := context.WithTimeout(logging.RootContext("observability", "error_tracker_constructor_close"), 5*time.Second)
		defer closeCancel()
		panicValue := recover()
		if panicValue != nil {
			observability.ReportPanic(closeCtx, panicValue, map[string]string{
				"event":     "server.boot.constructor_panic",
				"operation": "app.New",
			})
		} else if err != nil {
			observability.ReportError(closeCtx, err, map[string]string{
				"event":     "server.boot.constructor_failed",
				"operation": "app.New",
			})
		}
		if closeErr := errorTrackerClose(closeCtx); closeErr != nil {
			logging.LogInfraWarning(closeCtx, "server.boot.error_tracker_close_failed", "app.New", "constructor_cleanup", closeErr)
		}
		if panicValue != nil {
			panic(panicValue)
		}
	}()

	logBridgeCtx, logBridgeCancel := context.WithTimeout(logging.RootContext("observability", "otlp_logs_init"), 5*time.Second)
	defer logBridgeCancel()
	otlpLogHandler, otlpLogClose, otlpLogErr := observability.InitOTLPLogHandler(
		logBridgeCtx,
		cfg.AppName,
		cfg.OTLPEndpoint,
		cfg.AppEnv.IsDevelopment(),
		string(cfg.AppEnv),
	)
	if otlpLogErr != nil {
		otlpLogClose = func(context.Context) error { return nil }
	}

	configureBootLogging(cfg, otlpLogHandler)
	if otlpLogErr != nil {
		logging.InfraEvent(
			logging.RootContext("observability", "otlp_logs"), slog.LevelWarn, "observability.otel.logs.disabled",
			logging.ErrorAttr(otlpLogErr),
			slog.String("endpoint", cfg.OTLPEndpoint),
			slog.String(logging.FieldFailureStep, "otlp_log_handler_init"),
			slog.Bool(logging.FieldRetryable, true),
		)
	}

	if errorTrackerErr != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.error_tracker_init_failed", "app.New", "init_error_tracker", errorTrackerErr)
		return nil, fmt.Errorf("init error tracker: %w", errorTrackerErr)
	}

	ctx, cancel := context.WithTimeout(logging.RootContext("server", "infra_init"), 30*time.Second)
	defer cancel()

	infra, err := newApplicationInfra(ctx, cfg)
	if err != nil {
		closeCtx := logging.RootContext("observability", "otlp_logs_close")
		if closeErr := otlpLogClose(closeCtx); closeErr != nil {
			logging.InfraEvent(
				closeCtx, slog.LevelWarn, "observability.otel.logs.close_failed",
				logging.ErrorAttr(closeErr),
				slog.String(logging.FieldFailureStep, "otlp_log_handler_close"),
			)
		}
		logging.LogInfraFailure(ctx, "server.boot.infra_init_failed", "app.New", "new_infra", err)
		return nil, err
	}
	infra.LogsClose = otlpLogClose
	db := infra.DB
	operatorDB := infra.BypassDB
	if operatorDB == nil {
		operatorDB = db
	}
	if err := seed.EnsurePlatformOperator(ctx, operatorDB); err != nil {
		logging.LogInfraFailure(ctx, "server.boot.platform_operator_failed", "app.New", "ensure_platform_operator", err)
		return nil, fmt.Errorf("ensure platform operator: %w", err)
	}
	readDB := infra.ReadDB
	jobsDB := infra.JobsDB
	rdb := infra.RDB
	jobsPool := infra.JobsPool
	eventBus := infra.EventBus

	if opts.DomainEventHook != nil && eventBus != nil {
		eventBus.Subscribe("*", "core_domain_event_bridge", func(evCtx context.Context, ev events.Event) error {
			if strings.HasPrefix(string(ev.Type), "pad.") {
				return nil
			}
			opts.DomainEventHook(evCtx, ev)
			return nil
		})
	}
	core, err := wireApplicationBootCoreWithOptions(cfg, infra, coreBootOptions{
		SessionResolver:          opts.SessionResolver,
		AllowStandaloneAuthPaths: opts.AllowStandaloneAuthPaths,
	})
	if err != nil {
		return nil, err
	}
	entityRepo := core.entityRepo
	eventOutbox := core.eventOutbox
	auditPool := core.auditPool
	services := core.services
	moduleRegistry := core.moduleRegistry

	stack, err := buildHTTPStack(cfg, infra, core)
	if err != nil {
		return nil, err
	}
	router, jobHealth, impersonationAuditWriter, jobStatusesSlot := stack.router, stack.jobHealth, stack.impersonationAuditWriter, stack.jobStatusesSlot
	wsHubCancel := stack.wsHubCancel

	handler := http.Handler(router)
	if opts.WrapHTTPHandler != nil {
		handler = opts.WrapHTTPHandler(router)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		MaxHeaderBytes:    1 << 20,
		// net/http logs accept/TLS and similar issues to ErrorLog; route through slog
		// so they follow the same sinks (including OTLP) in dev and production.
		ErrorLog: slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}
	tlsCfg, err := platformhttp.BuildServerTLS(cfg)
	if err != nil {
		wsHubCancel()
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.mtls_config_failed", "app.New", "build_server_tls", err)
		return nil, fmt.Errorf("mTLS: %w", err)
	}
	if tlsCfg != nil {
		srv.TLSConfig = tlsCfg
	}

	// --- Background jobs (job health reported to readiness) ---
	// Pass dbPool (circuit-breaker-wrapped) so background job DB calls are
	// protected by the circuit breaker, consistent with all other DB callers.
	jobRunner, err := startBackgroundJobs(
		logging.RootContext("server", "background_jobs"),
		cfg,
		jobsPool,
		entityRepo,
		eventOutbox,
		eventBus,
		services.Deps.EmailSvc,
		jobHealth,
		services,
		moduleRegistry,
	)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.background_jobs_failed", "app.New", "start_background_jobs", err)
		return nil, err
	}
	// Merge the runner's per-job health (panics/crashes) with the job-health store's
	// logical run outcomes (e.g. "recent_failure") so /readyz reflects jobs that
	// completed but failed, not only jobs that panicked.
	*jobStatusesSlot = func() map[string]string {
		m := jobRunner.HealthStatus()
		if m == nil {
			m = map[string]string{}
		}
		for k, v := range jobHealth.Statuses() {
			m[k] = v
		}
		return m
	}
	platformadmin.SetHealthProbes(healthProbes(stack.operations, infra.RDB))
	platformadmin.SetBackgroundJobsLister(func() []platformadmin.BackgroundJobSnapshot {
		return platformadmin.Snapshots(jobRunner.Status(), jobHealth.Statuses())
	})

	// --- Workflow canvas scheduler (cron + ERP event triggers) ---
	moduleRegistry.startBackgroundModules(logging.RootContext("workflow", "bootstrap"))

	closers := buildShutdownClosers(
		infra,
		rdb,
		errorTrackerClose,
		auditPool,
		impersonationAuditWriter,
	)
	errorTrackerOwnedByConstructor = false

	return &Application{
		cfg:            cfg,
		httpServer:     srv,
		mtlsCertFile:   cfg.MTLSCertFile,
		mtlsKeyFile:    cfg.MTLSKeyFile,
		db:             db,
		readDB:         readDB,
		jobsDB:         jobsDB,
		ownsDBPools:    infra.OwnsDBPools,
		bypassDB:       infra.BypassDB,
		ownsBypassDB:   infra.OwnsBypassDB,
		dbPool:         infra.DBPool,
		services:       core.services,
		jwtMgr:         core.jwtMgr,
		router:         router,
		operations:     stack.operations,
		rdb:            rdb,
		eventBus:       eventBus,
		jobRunner:      jobRunner,
		closers:        closers,
		moduleRegistry: moduleRegistry,
		draining:       stack.draining,
		wsHubCancel:    wsHubCancel,
	}, nil
}
