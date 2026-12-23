package app

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/backupstatus"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// httpStack is the request-serving half of the application: the handlers and
// the router built on the infrastructure and the wired modules. [New] and the
// contract tests both build it here, so tests exercise the production router.
type httpStack struct {
	router                   *chi.Mux
	jobHealth                *jobs.JobHealthStore
	impersonationAuditWriter *platformhttp.ImpersonationAuditWriter
	jobStatusesSlot          *func() map[string]string
	wsHubCancel              context.CancelFunc
	// draining makes /readyz fail once shutdown starts.
	draining   *atomic.Bool
	operations *operationsReader
}

func buildHTTPStack(cfg platformcfg.Config, infra *Infra, core *applicationBootCore) (*httpStack, error) {
	return buildHTTPStackWithMode(cfg, infra, core, false)
}

func buildHTTPStackWithMode(cfg platformcfg.Config, infra *Infra, core *applicationBootCore, embedded bool) (*httpStack, error) {
	services := core.services
	applyPluginCapabilityGates(services)

	logging.InfraEvent(
		logging.RootContext("server", "modules"), slog.LevelInfo, "server.modules.registered",
		slog.Any("modules", core.moduleRegistry.Names()),
	)

	filesHandler, err := buildFilesHandler(cfg)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.files_handler_failed", "app.New", "build_files_handler", err)
		return nil, err
	}

	platformhttp.ConfigureInternalErrorDetail(!cfg.AppEnv.IsProductionLike())
	platformhttp.ConfigureErrorTypeBaseURL(cfg.ErrorTypeBaseURL)
	platformhttp.ConfigureTimeouts(
		cfg.CRUDTimeoutSeconds,
		cfg.ExportTimeoutSeconds,
		cfg.FunctionTimeoutSeconds,
		cfg.AITimeoutSeconds,
	)

	handlers, err := buildCoreHTTPHandlers(
		cfg,
		infra.RDB,
		core.entityRepo,
		core.txMgr,
		infra.Cache,
		core.eventOutbox,
		infra.EventBus,
		core.auditWriter,
		core.funcRegistry,
		services,
	)
	if err != nil {
		return nil, err
	}
	wsHub, wsHubCancel := startRuntimeHub(infra.RDB, infra.EventBus, infra.Cache, services.PluginEnabled)

	draining := &atomic.Bool{}
	operations := &operationsReader{
		db: infra.JobsPool, outbox: core.eventOutbox, audit: core.auditPool, capabilities: services.ServiceRegistry,
		backup: backupstatus.Reader{DB: infra.JobsPool, MaxAge: cfg.BackupMaxAge, Expected: cfg.SingleUnit},
	}
	router, jobHealth, impersonationAuditWriter, jobStatusesSlot, err := wireApplicationHTTPRouter(
		cfg,
		infra,
		core,
		filesHandler,
		handlers,
		wsHub,
		draining,
		operations,
		embedded,
	)
	if err != nil {
		wsHubCancel()
		return nil, err
	}
	return &httpStack{
		router:                   router,
		jobHealth:                jobHealth,
		impersonationAuditWriter: impersonationAuditWriter,
		jobStatusesSlot:          jobStatusesSlot,
		wsHubCancel:              wsHubCancel,
		draining:                 draining,
		operations:               operations,
	}, nil
}
