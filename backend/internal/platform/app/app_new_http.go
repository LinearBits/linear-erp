package app

import (
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func wireApplicationHTTPRouter(
	cfg platformcfg.Config,
	infra *Infra,
	core *applicationBootCore,
	filesHandler *platformhttp.FilesHandler,
	handlers *coreHTTPHandlers,
	wsHub *adaptershttp.WSHub,
	draining *atomic.Bool,
	operations *operationsReader,
	embedded bool,
) (*chi.Mux, *jobs.JobHealthStore, *platformhttp.ImpersonationAuditWriter, *func() map[string]string, error) {
	db := infra.DB
	rdb := infra.RDB
	dbPool := infra.DBPool
	readPool := infra.ReadPool
	eventBus := infra.EventBus
	jwtMgr := core.jwtMgr
	authMW := core.authMW
	apiKeyMW := core.apiKeyMW
	entityRepo := core.entityRepo
	queries := core.queries
	platformHandler := core.platformHandler
	auditPool := core.auditPool
	services := core.services
	moduleRegistry := core.moduleRegistry
	integrationsHandler := handlers.integrations
	entityHandler := handlers.entity
	funcHandler := handlers.functions

	// --- Router ---
	router := chi.NewRouter()
	router.Use(BuildRootMiddlewareWithMode(cfg, embedded))
	router.Use(observability.MetricsMiddleware)
	if !embedded {
		router.Use(platformhttp.DevSPARedirectMiddleware(cfg.AppEnv.IsDevelopment(), ""))
	}

	jobHealth := jobs.NewJobHealthStore()
	// Background jobs start after the router is built; New fills jobStatuses in then.
	var jobStatuses func() map[string]string

	registerHealthChecksWithMode(router, db, rdb, jobHealth, auditPool, cfg.MigrationTree(), func() map[string]string {
		if jobStatuses != nil {
			return jobStatuses()
		}
		return map[string]string{}
	}, operations, draining, cfg.MetricsBearerToken, embedded)
	if cfg.APIDocsEnabled {
		openAPISpecHandler := platformhttp.OpenAPISpecHandler("docs/swagger/swagger.json")
		router.Get("/openapi.json", openAPISpecHandler)
		apiDocsHandler := platformhttp.APIDocsHandler("docs/api/index.html")
		router.Get("/docs", apiDocsHandler)
		router.Get("/docs/", apiDocsHandler)
	}

	authRouteDeps := authenticatedRouteDeps{
		funcHandler:          funcHandler,
		entityHandler:        entityHandler,
		integrationsHandler:  integrationsHandler,
		filesHandler:         filesHandler,
		wsHub:                wsHub,
		jwtMgr:               jwtMgr,
		sessionResolver:      core.sessionResolver,
		tenantSecurity:       services.Deps.TenantSecurity,
		corsOrigins:          cfg.CORSOrigins,
		moduleRegistry:       moduleRegistry,
		queries:              queries,
		rdb:                  rdb,
		dbPool:               dbPool,
		functionRateLimitRPM: mergeFunctionRateLimits(defaultExpensiveFunctionLimits(), cfg.FunctionRateLimitRPM),
		pluginsHandler: newPluginsHandler(services.Plugins, services.PluginEnabled, dbPool, enablementPublisher{infra.Cluster}, pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)).
			withEventBus(eventBus).
			withOutbox(core.eventOutbox).
			withTenantToggleAllowList(cfg.TenantToggleablePlugins).
			withModules(moduleRegistry.Modules()),
		bootstrapHandler: newBootstrapHandler(dbPool, services.Plugins, services.PluginEnabled, resolveUserCompanies(services)).withLinearBitsSignIn(embedded).
			withShopBackups(cfg),
		pluginHost:             services.Plugins,
		pluginEnablementReader: services.PluginEnabled,
		moduleServices:         services,
	}
	// Authenticated middleware stages:
	// 1. Host resolution 2. Authentication (API key + JWT) 3. Company scope
	// 4. Rate limit 5. Plugin gating 6. Origin + CSRF
	tenantResolver, err := resolveTenantResolver(services.ServiceRegistry)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	authMiddleware, impersonationAuditWriter := buildAuthenticatedMiddleware(
		cfg,
		rdb,
		apiKeyMW,
		authMW,
		queries,
		tenantResolver,
		entityRepo,
		services.Plugins,
		services.PluginEnabled,
		services.Deps.TenantSecurity,
	)
	authRouteDeps.impersonationAudit = impersonationAuditWriter

	// Public API (v1). chi invokes the callback immediately, so a mount error
	// is available before this function returns.
	var mountErr error
	router.Route("/api/v1/public", func(r chi.Router) {
		if cfg.RateLimitPerMin > 0 {
			r.Use(ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, time.Minute))
		}
		r.Use(platformhttp.HostTenantMiddleware(tenantResolver, cfg.AppBaseDomain))
		r.Use(platformhttp.OriginCheckMiddleware(cfg.CORSOrigins, isSignedWebhookRequest))
		r.Use(PluginGatingMiddleware(services.Plugins, services.PluginEnabled))
		r.Get("/files/*", filesHandler.HandlePublicFile)
		mountErr = mountPublicModuleRoutes(r, &authRouteDeps)
	})
	if mountErr != nil {
		return nil, nil, nil, nil, mountErr
	}

	// Versioned API (v1).
	router.Route("/api/v1", func(r chi.Router) {
		for _, mw := range authMiddleware {
			r.Use(mw)
		}
		if gate := subscriptionWriteGate(queries, funcHandler); gate != nil {
			r.Use(gate)
		}
		mountErr = mountAuthenticatedRoutes(r, &authRouteDeps)
	})
	if mountErr != nil {
		return nil, nil, nil, nil, mountErr
	}

	// Platform-only routes (cross-tenant platform admin: no tenant in JWT; can list all tenants).
	router.Route("/api/platform", func(r chi.Router) {
		if cfg.RateLimitPerMin > 0 {
			r.Use(ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, 1*time.Minute))
		}
		r.Use(platformhttp.OriginCheckMiddleware(cfg.CORSOrigins))
		r.Use(authMW)
		r.Use(platformhttp.ActiveUserMiddleware())
		r.Use(platformhttp.TenantScopeMiddleware(nil))
		r.Use(platformhttp.RequirePlatformSuperUser)
		r.Get("/tenants", platformHandler.HandleListTenants)
		// Plugin topology — platform-admin only (be-pluginz-unauthenticated: was mounted on root with no auth).
		RegisterPluginHealthEndpoint(r, services.Plugins, services.ServiceRegistry)
	})

	// Platform-admin-only routes under narrow prefixes.
	// A nil outbox must stay a nil interface, or the routes would call into it.
	var deadLetters deadLetterQueue
	if core.eventOutbox != nil {
		deadLetters = core.eventOutbox
	}
	mountPlatformAdminRoutes(router, cfg, rdb, authMW, deadLetters, dbpkg.NewReadWritePool(dbPool, readPool), services.Plugins)
	mountAnnouncementRoutes(router, cfg, rdb, authMW, dbPool, wsHub)
	mountDemoRequestRoutes(router, cfg, rdb, authMW, dbPool)

	return router, jobHealth, impersonationAuditWriter, &jobStatuses, nil
}
