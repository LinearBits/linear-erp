package app

import (
	"fmt"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys"
	apikeysrepo "github.com/LinearBits/linear-erp/internal/modules/apikeys/repository"
	"github.com/LinearBits/linear-erp/internal/platform/actionrules"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type applicationBootCore struct {
	jwtMgr          *platformauth.JWTManager
	authMW          func(http.Handler) http.Handler
	sessionResolver platformhttp.SessionClaimsResolver
	apiKeyMW        func(http.Handler) http.Handler
	entityRepo      repository.EntityRepository
	queries         *dbgen.Queries
	platformHandler *platformhttp.PlatformHandler
	txMgr           *typedrepo.TxManager
	eventOutbox     *outbox.PostgresOutbox
	auditPool       *platformaudit.WorkerPool
	auditWriter     platformaudit.Writer
	services        *ModuleServices
	moduleRegistry  *ModuleRegistry
	funcRegistry    *functions.Registry
}

type coreBootOptions struct {
	SessionResolver           platformhttp.SessionClaimsResolver
	HostSignInMethods         func() []string
	ExternalMailSender        platformemail.ExternalSendFunc
	ExternalMailMessageSender platformemail.ExternalMessageFunc
	Embedded                  bool
	AllowStandaloneAuthPaths  bool
}

func wireApplicationBootCore(cfg platformcfg.Config, infra *Infra) (*applicationBootCore, error) {
	return wireApplicationBootCoreWithOptions(cfg, infra, coreBootOptions{})
}

func wireApplicationBootCoreWithOptions(cfg platformcfg.Config, infra *Infra, opts coreBootOptions) (*applicationBootCore, error) {
	db := infra.DB
	rdb := infra.RDB
	dbPool := infra.DBPool
	readPool := infra.ReadPool
	eventBus := infra.EventBus

	jwtMgr, err := buildJWTManager(cfg, rdb)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.jwt_init_failed", "app.New", "build_jwt_manager", err)
		return nil, fmt.Errorf("jwt: %w", err)
	}
	disableStandalone := opts.Embedded || (opts.SessionResolver != nil && !opts.AllowStandaloneAuthPaths)
	authMW := platformhttp.AuthMiddlewareWithOptions(jwtMgr, opts.SessionResolver, disableStandalone)
	apiKeyRepo := apikeysrepo.NewRepository(dbpkg.NewReadWritePool(dbPool, readPool))
	apiKeyVerifier := apikeys.NewVerifierAdapter(apiKeyRepo)
	apiKeyMW := platformhttp.APIKeyMiddleware(apiKeyVerifier)

	configureRepositoryLogging(cfg, db)
	entityRepo := repository.NewPostgresEntityRepository(dbpkg.NewReadWritePool(dbPool, readPool))
	entityRepo.SetCreateAccess(platformauth.MayCreateWith)
	queries := dbgen.New(dbPool)
	platformHandler := platformhttp.NewPlatformHandler(repository.NewTenantDirectory(queries))
	txMgr := typedrepo.NewTxManager(dbPool)

	eventOutbox := outbox.NewPostgresOutbox(dbPool)
	eventOutbox.SetRetention(time.Duration(cfg.OutboxRetentionHours) * time.Hour)

	auditPool, _, auditWriter := buildAuditWriters(entityRepo, cfg)
	configurePlatformAuthLoaders(dbPool, auditWriter)

	deps, services, err := wireModuleServicesWithOptions(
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
		opts,
	)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.module_services_wiring_failed", "app.New", "wire_module_services", err)
		return nil, fmt.Errorf("wire module services: %w", err)
	}

	moduleRegistry, funcRegistry, err := registerModulesAndFunctions(deps, services)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.module_registration_failed", "app.New", "register_modules", err)
		return nil, fmt.Errorf("register modules: %w", err)
	}
	funcRegistry.SetCallGuard(actionrules.Guard(callscope.Guard(entityRepo), services.Deps.Rules, entityRepo, funcRegistry))

	if err := validateBootRegistries(services, funcRegistry); err != nil {
		return nil, err
	}

	return &applicationBootCore{
		jwtMgr:          jwtMgr,
		authMW:          authMW,
		sessionResolver: opts.SessionResolver,
		apiKeyMW:        apiKeyMW,
		entityRepo:      entityRepo,
		queries:         queries,
		platformHandler: platformHandler,
		txMgr:           txMgr,
		eventOutbox:     eventOutbox,
		auditPool:       auditPool,
		auditWriter:     auditWriter,
		services:        services,
		moduleRegistry:  moduleRegistry,
		funcRegistry:    funcRegistry,
	}, nil
}
