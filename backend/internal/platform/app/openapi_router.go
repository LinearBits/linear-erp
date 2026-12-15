package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// openapiStubPool satisfies db.Pool for offline route enumeration only.
type openapiStubPool struct{}

func (openapiStubPool) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return openapiStubRows{}, nil
}

type openapiStubRows struct{}

func (openapiStubRows) Close()                                       {}
func (openapiStubRows) Err() error                                   { return nil }
func (openapiStubRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (openapiStubRows) Conn() *pgx.Conn                              { return nil }
func (openapiStubRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (openapiStubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (openapiStubRows) Next() bool                                   { return false }
func (openapiStubRows) RawValues() [][]byte                          { return nil }
func (openapiStubRows) Scan(_ ...any) error                          { return nil }
func (openapiStubRows) Values() ([]any, error)                       { return nil, nil }

func (openapiStubPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return openapiStubRow{}
}

func (openapiStubPool) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), nil
}

func (openapiStubPool) Begin(_ context.Context) (pgx.Tx, error) {
	return nil, errors.New("openapi stub pool")
}

func (openapiStubPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return openapiStubPool{}.Begin(ctx)
}

type openapiStubRow struct{}

func (openapiStubRow) Scan(_ ...any) error { return pgx.ErrNoRows }

// offlineWiring is the module wiring built over openapiStubPool, a pool that
// answers every query with no rows, for enumerating routes and metadata
// without a database.
type offlineWiring struct {
	pool       openapiStubPool
	entityRepo repository.EntityRepository
	deps       pluginkit.ServiceDeps
	services   *ModuleServices
}

// wireOfflineModuleServices wires every module the way server boot does, over
// openapiStubPool.
func wireOfflineModuleServices(cfg platformcfg.Config) (offlineWiring, error) {
	pool := openapiStubPool{}
	rwPool := db.NewReadWritePool(pool, pool)
	entityRepo := repository.NewPostgresEntityRepository(rwPool)
	deps, services, err := wireModuleServices(
		entityRepo,
		dbgen.New(pool),
		events.NewBus(),
		typedrepo.NewTxManager(pool),
		outbox.NewPostgresOutbox(pool),
		cfg,
		nil,
		rwPool,
		pool,
		authcore.NewJWTManager(cfg.JWTSecret, time.Hour),
		crud.NoopAuditWriter{},
		nil,
	)
	return offlineWiring{pool: pool, entityRepo: entityRepo, deps: deps, services: services}, err
}

// BuildOpenAPIRouter constructs a chi router mirroring production route registration
// with nil-safe stub deps suitable for offline OpenAPI / routes.json generation.
func BuildOpenAPIRouter() (chi.Router, error) {
	cfg := openAPICfg()

	w, err := wireOfflineModuleServices(cfg)
	deps, services := w.deps, w.services
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_router_module_wiring_failed", "app.BuildOpenAPIRouter", "wire_module_services", err)
		return nil, err
	}

	moduleRegistry, funcRegistry, err := registerModulesAndFunctions(deps, services)
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_router_module_registration_failed", "app.BuildOpenAPIRouter", "register_modules", err)
		return nil, err
	}

	host := services.Plugins
	enabled := services.PluginEnabled

	entityHandler := adaptershttp.NewEntityHandler(services.Deps.CRUD, deps.TxMgr, nil, deps.Outbox, pluginkit.AuthorizationFromRegistry(services.ServiceRegistry))
	funcHandler, err := buildFunctionHandler(w.entityRepo, funcRegistry, functionHandlerServices{
		pluginHost: host,
		enabled:    enabled,
	})
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_router_function_handler_failed", "app.BuildOpenAPIRouter", "build_function_handler", err)
		return nil, err
	}

	integrationsHandler := adaptershttp.NewIntegrationsHandler(cfg, nil, pluginkit.AIFromRegistry(services.ServiceRegistry), pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)).
		WithEmailService(services.Deps.EmailSvc)
	filesHandler, err := buildFilesHandler(cfg)
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("server", "openapi"), "server.boot.openapi_router_files_handler_failed", "app.BuildOpenAPIRouter", "build_files_handler", err)
		return nil, err
	}

	routeDeps := &authenticatedRouteDeps{
		funcHandler:            funcHandler,
		entityHandler:          entityHandler,
		integrationsHandler:    integrationsHandler,
		filesHandler:           filesHandler,
		wsHub:                  adaptershttp.NewWSHub(),
		moduleRegistry:         moduleRegistry,
		functionRateLimitRPM:   defaultExpensiveFunctionLimits(),
		pluginsHandler:         newPluginsHandler(host, enabled, w.pool, nil, pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)),
		bootstrapHandler:       newBootstrapHandler(w.pool, host, enabled, nil),
		pluginHost:             host,
		pluginEnablementReader: enabled,
		moduleServices:         services,
	}

	router := chi.NewRouter()
	mountOpenAPICoreRoutes(router)

	var mountErr error
	router.Route("/api/v1/public", func(r chi.Router) {
		r.Get("/files/*", filesHandler.HandlePublicFile)
		mountErr = mountPublicModuleRoutes(r, routeDeps)
	})
	if mountErr != nil {
		return nil, mountErr
	}

	router.Route("/api/v1", func(r chi.Router) {
		mountErr = mountAuthenticatedRoutes(r, routeDeps)
	})
	if mountErr != nil {
		return nil, mountErr
	}

	router.Route("/api/platform", func(r chi.Router) {
		r.Get("/tenants", openapiStubHandler)
		RegisterPluginHealthEndpoint(r, host, services.ServiceRegistry)
	})

	mountPlatformAdminRoutes(router, cfg, nil, openapiNoopAuthMiddleware, nil, w.pool, host)

	return router, nil
}

func openapiNoopAuthMiddleware(next http.Handler) http.Handler {
	return next
}

func mountOpenAPICoreRoutes(r chi.Router) {
	stub := http.HandlerFunc(openapiStubHandler)
	r.Get("/healthz", stub)
	r.Get("/health", stub)
	r.Get("/api/health", stub)
	r.Get("/readyz", stub)
	r.Get("/workerz", stub)
	r.Get("/startupz", stub)
	r.Get("/version", stub)
	r.Get("/openapi.json", stub)
	r.Get("/metrics", stub)
	r.Get("/docs", stub)
	r.Get("/docs/", stub)
}

func openapiStubHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func openAPICfg() platformcfg.Config {
	return platformcfg.Config{
		AppEnv:          "development",
		JWTSecret:       "openapi-generation-secret-minimum-32",
		EncryptionKey:   make([]byte, secretbox.KeySize),
		FileUploadDir:   os.TempDir(),
		FileUploadMaxMB: 10,
	}
}
