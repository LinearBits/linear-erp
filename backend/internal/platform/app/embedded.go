package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/platformadmin"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// EmbeddedDeps supplies shared host Linear Pad infrastructure when running
// ERP embedded inside the unified backend process.
type EmbeddedDeps struct {
	SharedDBPool    *pgxpool.Pool
	SessionResolver platformhttp.SessionClaimsResolver
	// HostSignInMethods lists the ways the host lets people sign in now.
	HostSignInMethods         func() []string
	ExternalMailSender        platformemail.ExternalSendFunc
	ExternalMailMessageSender platformemail.ExternalMessageFunc
	DomainEventHook           func(ctx context.Context, event events.Event)
	ErrorReporter             observability.HostReporter
}

// NewEmbeddedWithDeps initializes the embedded ERP backend wired directly to
// Linear Pad's shared database pool, session resolver, mail sender, and event bus.
func NewEmbeddedWithDeps(ctx context.Context, cfg platformcfg.Config, edeps EmbeddedDeps) (*Application, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	bootCtx, cancel := context.WithTimeout(logging.WithOperation(ctx, "erp", "embedded_boot"), 30*time.Second)
	defer cancel()

	infra, err := newInfraWithOptions(bootCtx, cfg, edeps.SharedDBPool, true)
	if err != nil {
		return nil, fmt.Errorf("erp infra init: %w", err)
	}
	restoreReporter := observability.UseHostReporter(edeps.ErrorReporter)
	success := false
	defer func() {
		if !success {
			restoreReporter()
			if infra.RDB != nil {
				_ = infra.RDB.Close()
			}
			if infra.OwnsBypassDB && infra.BypassDB != nil {
				infra.BypassDB.Close()
			}
			if infra.OwnsDBPools {
				if infra.DB != nil {
					infra.DB.Close()
				}
				if infra.ReadDB != nil && infra.ReadDB != infra.DB {
					infra.ReadDB.Close()
				}
				if infra.JobsDB != nil && infra.JobsDB != infra.DB {
					infra.JobsDB.Close()
				}
			}
		}
	}()

	if edeps.DomainEventHook != nil && infra.EventBus != nil {
		infra.EventBus.Subscribe("*", "pad_domain_event_bridge", func(evCtx context.Context, ev events.Event) error {
			// Skip events that originated from Pad to prevent bidirectional loops.
			if strings.HasPrefix(string(ev.Type), "pad.") {
				return nil
			}
			edeps.DomainEventHook(evCtx, ev)
			return nil
		})
	}

	core, err := wireApplicationBootCoreWithOptions(cfg, infra, coreBootOptions{
		SessionResolver:           edeps.SessionResolver,
		HostSignInMethods:         edeps.HostSignInMethods,
		ExternalMailSender:        edeps.ExternalMailSender,
		ExternalMailMessageSender: edeps.ExternalMailMessageSender,
		Embedded:                  true,
	})
	if err != nil {
		return nil, fmt.Errorf("erp boot core: %w", err)
	}

	stack, err := buildHTTPStackWithMode(cfg, infra, core, true)
	if err != nil {
		return nil, fmt.Errorf("erp http stack: %w", err)
	}

	jobRunner, err := startBackgroundJobs(
		logging.RootContext("erp", "background_jobs"),
		cfg,
		infra.JobsPool,
		core.entityRepo,
		core.eventOutbox,
		infra.EventBus,
		core.services.Deps.EmailSvc,
		stack.jobHealth,
		core.services,
		core.moduleRegistry,
	)
	if err != nil {
		stack.wsHubCancel()
		return nil, fmt.Errorf("erp background jobs: %w", err)
	}

	jobStatusesFn := func() map[string]string {
		health := jobRunner.HealthStatus()
		extra := stack.jobHealth.Statuses()
		out := make(map[string]string, len(health)+len(extra))
		for k, v := range health {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	*stack.jobStatusesSlot = jobStatusesFn
	platformadmin.SetHealthProbes(healthProbes(stack.operations, infra.RDB))
	platformadmin.SetBackgroundJobsLister(func() []platformadmin.BackgroundJobSnapshot {
		return platformadmin.Snapshots(jobRunner.Status(), stack.jobHealth.Statuses())
	})

	core.moduleRegistry.startBackgroundModules(logging.RootContext("erp", "workflow_bootstrap"))

	closers := buildShutdownClosers(
		infra,
		infra.RDB,
		func(context.Context) error { return nil },
		core.auditPool,
		stack.impersonationAuditWriter,
	)
	closers = append(closers, namedCloser{name: "error_reporter", fn: func(context.Context) error {
		restoreReporter()
		return nil
	}})

	success = true
	return &Application{
		cfg:            cfg,
		router:         stack.router,
		db:             infra.DB,
		readDB:         infra.ReadDB,
		jobsDB:         infra.JobsDB,
		ownsDBPools:    infra.OwnsDBPools,
		bypassDB:       infra.BypassDB,
		ownsBypassDB:   infra.OwnsBypassDB,
		dbPool:         infra.DBPool,
		rdb:            infra.RDB,
		eventBus:       infra.EventBus,
		jobRunner:      jobRunner,
		closers:        closers,
		moduleRegistry: core.moduleRegistry,
		services:       core.services,
		jwtMgr:         core.jwtMgr,
		jobStatuses:    jobStatusesFn,
		operations:     stack.operations,
		draining:       stack.draining,
		wsHubCancel:    stack.wsHubCancel,
	}, nil
}

// Router returns the ERP HTTP handler (chi router serving /api/v1/*,
// /api/platform/*, /openapi.json, /docs, /workerz, /startupz, etc.).
func (a *Application) Router() http.Handler {
	if a == nil {
		return nil
	}
	if a.router != nil {
		return a.router
	}
	if a.httpServer != nil {
		return a.httpServer.Handler
	}
	return nil
}

// CloseEmbedded drains background jobs, modules, WebSocket hub, audit writers,
// Redis, and database pools cleanly within ctx.
func (a *Application) CloseEmbedded(ctx context.Context) error {
	if a == nil {
		return nil
	}
	if a.draining != nil {
		a.draining.Store(true)
	}
	if a.wsHubCancel != nil {
		a.wsHubCancel()
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), a.resourceCloseBudget())
		defer cancel()
	}
	a.closeResources(ctx)
	return nil
}

// PrimaryDB returns the underlying ERP primary pgxpool.
func (a *Application) PrimaryDB() *pgxpool.Pool {
	if a == nil {
		return nil
	}
	return a.db
}

// DBPool returns the RLS-aware ERP database pool.
func (a *Application) DBPool() dbpkg.Pool {
	if a == nil {
		return nil
	}
	return a.dbPool
}

// RedisClient returns the optional ERP Redis client (nil when running in-memory).
func (a *Application) RedisClient() *redis.Client {
	if a == nil {
		return nil
	}
	return a.rdb
}

// JWTManager returns the ERP JWT manager used for issuing/validating ERP tokens.
func (a *Application) JWTManager() *platformauth.JWTManager {
	if a == nil {
		return nil
	}
	return a.jwtMgr
}

// HandoffStore returns the single shared handoff code store wired into ERP auth.
func (a *Application) HandoffStore() *platformauth.HandoffCodeStore {
	if a == nil {
		return nil
	}
	return a.handoffStore
}

// ModuleServices returns the wired ERP module services container.
func (a *Application) ModuleServices() *ModuleServices {
	if a == nil {
		return nil
	}
	return a.services
}

// ModuleRegistry returns the registered ERP domain modules.
func (a *Application) ModuleRegistry() *ModuleRegistry {
	if a == nil {
		return nil
	}
	return a.moduleRegistry
}

// JobStatuses returns the live status map of ERP background jobs.
func (a *Application) JobStatuses() map[string]string {
	if a == nil || a.jobStatuses == nil {
		return map[string]string{}
	}
	return a.jobStatuses()
}

// EventBus returns the ERP domain event bus for in-process bidirectional event
// integration with Linear Pad.
func (a *Application) EventBus() *events.Bus {
	if a == nil {
		return nil
	}
	return a.eventBus
}

// Config returns the effective ERP configuration.
func (a *Application) Config() platformcfg.Config {
	if a == nil {
		return platformcfg.Config{}
	}
	return a.cfg
}

// Draining reports whether the embedded ERP application has begun shutting down.
func (a *Application) Draining() bool {
	return a != nil && a.draining != nil && a.draining.Load()
}
