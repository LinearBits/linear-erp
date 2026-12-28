package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	sharedlogging "github.com/LinearBits/linear-bits/shared/logging"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailallowance"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

func wireModuleServices(
	entityRepo repository.EntityRepository,
	queries *dbgen.Queries,
	eventBus *events.Bus,
	txMgr db.TxManager,
	eventOutbox *outbox.PostgresOutbox,
	cfg platformcfg.Config,
	rdb *redis.Client,
	dbPool db.Pool,
	readPool db.Pool,
	jwtMgr *platformauth.JWTManager,
	auditWriter platformaudit.Writer,
	externalMailSender platformemail.ExternalSendFunc,
) (pluginkit.ServiceDeps, *ModuleServices, error) {
	return wireModuleServicesWithOptions(
		entityRepo,
		queries,
		eventBus,
		txMgr,
		eventOutbox,
		cfg,
		rdb,
		dbPool,
		readPool,
		jwtMgr,
		auditWriter,
		coreBootOptions{ExternalMailSender: externalMailSender},
	)
}

func wireModuleServicesWithOptions(
	entityRepo repository.EntityRepository,
	queries *dbgen.Queries,
	eventBus *events.Bus,
	txMgr db.TxManager,
	eventOutbox *outbox.PostgresOutbox,
	cfg platformcfg.Config,
	rdb *redis.Client,
	dbPool db.Pool,
	readPool db.Pool,
	jwtMgr *platformauth.JWTManager,
	auditWriter platformaudit.Writer,
	opts coreBootOptions,
) (pluginkit.ServiceDeps, *ModuleServices, error) {
	if entityRepo == nil || queries == nil || eventBus == nil || txMgr == nil || eventOutbox == nil ||
		dbPool == nil || readPool == nil || jwtMgr == nil || auditWriter == nil {
		return pluginkit.ServiceDeps{}, &ModuleServices{}, errors.New("wire module services: entity repository, queries, event bus, transaction manager, outbox, pools, JWT manager and audit writer are required")
	}
	features.RegisterCompanyFlags(features.NewCompanyFlags(entityRepo))
	features.UseTxManager(txMgr)

	emailSvc := buildPlatformEmailService(cfg, opts.ExternalMailSender, opts.ExternalMailMessageSender)

	rwPool := db.NewReadWritePool(dbPool, readPool)
	wireSetupAdminTenantGuard(dbPool)

	companyMail := companymail.New(cfg, rwPool, auditWriter)
	emailSvc.WithOwnServers(companyMail).WithSharedRules(mailallowance.New(rwPool, cfg.WorkspaceMailDailyLimit), cfg.MailReservedSenderNames)

	// Initialize the service registry for capability-based dependency injection.
	// This allows modules to resolve cross-module dependencies at runtime without
	// compile-time imports, breaking the module→module import cycles.
	registry := pluginkit.NewServiceRegistry()
	crudRegistry := crud.DefaultRegistry()
	entityRegistry := entityregistry.DefaultRegistry()
	pluginRegistry := pluginkit.DefaultRegistry()
	crudPort := crud.NewCRUDPort(entityRepo)

	var handoffStore any
	if !opts.Embedded {
		handoffStore = platformauth.NewHandoffCodeStore(rdb)
	}

	var records *entityaccess.Resolver
	rules := companyRules(entityRepo, rwPool, func() *entityaccess.Resolver { return records })
	announce := rules.Outbox(eventOutbox)
	records = entityaccess.NewResolver(crudRegistry, crudPort, eventBus, rdb, announce, txMgr)

	egress := pluginkit.NewSafeEgress(0)
	companyText := companytext.New(cfg, rwPool, auditWriter, egress)

	deps := pluginkit.ServiceDeps{
		Config:       cfg,
		Embedded:     opts.Embedded,
		Clock:        pluginkit.SystemClock{},
		EgressPort:   egress,
		TxMgr:        txMgr,
		EventBus:     eventBus,
		Outbox:       announce,
		Audit:        auditWriter,
		Redis:        rdb,
		DB:           rwPool,
		ReadPool:     readPool,
		JWT:          jwtMgr,
		HandoffStore: handoffStore,
		EmailSvc:     emailSvc,
		Mail:         mailqueue.New(rwPool, txMgr, emailSvc, time.Now),
		CompanyMail:  companyMail,
		Texts:        textqueue.New(rwPool, txMgr, companyText, time.Now),
		CompanyText:  companyText,
		Registry:     registry,
		CRUD:         crudPort,
		EntityCRUD:   crudRegistry.Binder(),
		Rules:        rules,
	}
	deps.OnlinePay = onlinepay.New(
		cfg, rwPool, txMgr, auditWriter, deps.Clock.Now,
		onlinepay.NewStripe(deps.EgressPort, ""),
		onlinepay.NewRevolut(deps.EgressPort, "", ""),
	)
	deps.CompanyAccess = queries
	deps.TenantSecurity = erpsecurity.NewStore(rwPool)
	if opts.SessionResolver != nil {
		deps.TenantSecurity.UseHostSignIn(opts.HostSignInMethods)
	}

	// Resolve plugin host before HR/Mfg services so deps.PluginEnabled is available.
	pluginHost, pluginEnabled, err := bootstrapPluginsWithRegistryAndEntities(logging.RootContext("server", "plugins"), dbPool, pluginRegistry, entityRegistry)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "modules"), "server.modules.plugin_host_bootstrap_failed", "app.wireModuleServices", "bootstrap_plugins", err)
		return deps, &ModuleServices{Deps: deps}, fmt.Errorf("plugin host bootstrap failed: %w", err)
	}
	// The composition root builds exactly one Host and one registry; Resolve
	// applies the Host's gates (SetActiveHost) to every capability lookup.
	pluginHost.AttachRegistry(registry)
	platformauth.SetBranchRegisters(pluginkit.NewPort(registry, pluginkit.POSRegistersCapability).Resolve)
	pluginkit.SetActiveHost(pluginHost)
	deps.PluginEnabled = func(ctx context.Context, tenantID, pluginID string) (bool, error) {
		ok, err := pluginHost.IsModuleEnabled(ctx, pluginEnabled, tenantID, pluginID)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pluginkit.enablement_check_failed",
				slog.String("tenant_id", tenantID),
				slog.String("plugin_id", pluginID),
				slog.String("module", "plugin_host"),
				slog.String("operation", "check_enablement"),
				slog.String("failure_location", "platform.app.wireModuleServices.PluginEnabled"),
				logging.ErrorAttr(err),
			)
			return false, err
		}
		return ok, nil
	}

	deps.Extensions = extensions.NewRegistry(deps.PluginEnabled)
	crudRegistry.SetExtensions(deps.Extensions)
	crudRegistry.SetRules(deps.Rules)
	crudRegistry.SetOutbox(deps.Outbox)
	crudRegistry.SetAudit(deps.Audit)

	ms := &ModuleServices{
		Deps:            deps,
		ServiceRegistry: registry,
		CRUDRegistry:    crudRegistry,
		EntityRegistry:  entityRegistry,
		PluginRegistry:  pluginRegistry,
	}
	ms.Plugins = pluginHost
	ms.PluginEnabled = pluginEnabled

	return deps, ms, nil
}

func buildAuthenticatedMiddleware(
	cfg platformcfg.Config,
	rdb *redis.Client,
	apiKeyMW func(http.Handler) http.Handler,
	authMW func(http.Handler) http.Handler,
	queries *dbgen.Queries,
	tenantResolver platformhttp.TenantResolver,
	entityRepo repository.EntityRepository,
	pluginHost *pluginkit.Host,
	enabled pluginkit.EnablementReader,
	tenantSecurity platformhttp.TenantSecuritySource,
) ([]func(http.Handler) http.Handler, *platformhttp.ImpersonationAuditWriter) {
	impersonationAuditWriter := platformhttp.NewImpersonationAuditWriter(entityRepo)
	var globalRateLimit platformhttp.Middleware
	var tenantRateLimit platformhttp.Middleware
	if cfg.RateLimitPerMin > 0 {
		globalRateLimit = ratelimit.DistributedRateLimitMiddleware(rdb, cfg.RateLimitPerMin, 1*time.Minute)
		tenantRateLimit = ratelimit.TenantRateLimitMiddleware(rdb, cfg.RateLimitPerMin*5)
	}
	stages := []platformhttp.MiddlewareStage{
		platformhttp.Stage(
			"host_resolution",
			platformhttp.HostTenantMiddleware(tenantResolver, cfg.AppBaseDomain),
		),
		platformhttp.Stage(
			"break_glass",
			platformhttp.BreakGlassMiddleware,
		),
		// Per client IP, before authentication: floods of bad tokens or keys
		// are refused before any credential lookup.
		platformhttp.Stage(
			"ip_rate_limit",
			globalRateLimit,
		),
		// Reject cross-site state-changing browser requests before auth
		// resolution, DB writes (e.g. ensurePlatformAdminUser), or tenant
		// rate-limit consumption.
		platformhttp.Stage(
			"request_policy",
			platformhttp.OriginCheckMiddleware(cfg.CORSOrigins),
		),
		platformhttp.Stage(
			"authentication",
			apiKeyMW,
			authMW,
			platformhttp.ActiveUserMiddleware(),
			platformhttp.TenantScopeMiddleware(impersonationAuditWriter),
			platformhttp.TenantIPAllowlistMiddleware(tenantSecurity),
			platformhttp.SignInRulesMiddleware(tenantSecurity),
		),
		platformhttp.Stage(
			"company_scope",
			platformhttp.RequireTenantContext(repository.NewTenantDirectory(queries)),
			platformhttp.ValidateCompanyScope(queries),
		),
		platformhttp.Stage(
			"rate_limit",
			tenantRateLimit,
			ratelimit.APIKeyRateLimitMiddleware(rdb, cfg.APIKeyRateLimitPerMin),
		),
		platformhttp.Stage(
			"plugin_gating",
			PluginGatingMiddleware(pluginHost, enabled),
		),
	}
	return platformhttp.FlattenStages(stages...), impersonationAuditWriter
}

// BuildRootMiddlewareWithMode configures the root middleware chain for either
// standalone or embedded Linear Pad hosting (skipping duplicate outer
// security headers and HTTPS redirects in embedded mode).
func BuildRootMiddlewareWithMode(cfg platformcfg.Config, embedded bool) func(http.Handler) http.Handler {
	common := platformhttp.CommonMiddleware(platformhttp.MiddlewareConfig{
		Embedded:                 embedded,
		CORSOrigins:              cfg.CORSOrigins,
		RequestTimeout:           cfg.RequestTimeout(),
		MaxBodySize:              cfg.MaxBodySize,
		IsDevelopment:            cfg.AppEnv.IsDevelopment(),
		DebugLogBodies:           cfg.DebugLogBodies,
		LogSuccessSampleEvery:    cfg.LogSuccessSampleEvery,
		LogSlowRequestMs:         cfg.LogSlowRequestMs,
		LogSuppressHealthMetrics: cfg.LogSuppressHealthMetrics,
		HTTPTrustedProxyCount:    cfg.HTTPTrustedProxyCount,
		LogHTTPClientMetadata:    cfg.LogHTTPClientMetadata,
		LogTraceparentHeader:     cfg.LogTraceparentHeader,
		EnableHTTPSRedirect:      !embedded && cfg.HTTPSRedirectEnabled(),
	})
	if embedded {
		return func(next http.Handler) http.Handler {
			wrapped := common(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wrapped.ServeHTTP(w, r.WithContext(sharedlogging.WithScope(r.Context(), sharedlogging.ScopeERP)))
			})
		}
	}
	return common
}
