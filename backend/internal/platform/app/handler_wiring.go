package app

import (
	"fmt"

	"github.com/redis/go-redis/v9"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type coreHTTPHandlers struct {
	integrations *adaptershttp.IntegrationsHandler
	entity       *adaptershttp.EntityHandler
	functions    *adaptershttp.FunctionHandler
}

func buildCoreHTTPHandlers(
	cfg platformcfg.Config,
	rdb *redis.Client,
	entityRepo repository.EntityRepository,
	txMgr db.TxManager,
	cacheStore *cache.Store,
	eventOutbox *outbox.PostgresOutbox,
	eventBus *events.Bus,
	auditWriter platformaudit.Writer,
	funcRegistry *functions.Registry,
	services *ModuleServices,
) (*coreHTTPHandlers, error) {
	authz := pluginkit.AuthorizationFromRegistry(services.ServiceRegistry)
	integrationsHandler := adaptershttp.NewIntegrationsHandler(cfg, rdb, pluginkit.AIFromRegistry(services.ServiceRegistry), authz).
		WithEmailService(services.Deps.EmailSvc).
		WithEgress(services.Deps.EgressPort)
	entityHandler := adaptershttp.NewEntityHandler(services.Deps.CRUD, txMgr, cacheStore, services.Deps.Outbox, authz).
		WithEventBus(eventBus).
		WithRedis(rdb).
		WithRegistry(services.CRUDRegistry).
		WithAudit(auditWriter).
		WithPluginGating(services.Plugins, services.PluginEnabled)
	if err := entityHandler.AssertSecureWiring(); err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.entity_handler_wiring_failed", "app.New", "assert_entity_handler_wiring", err)
		return nil, err
	}
	funcHandler, err := buildFunctionHandler(entityRepo, funcRegistry, functionHandlerServices{
		pluginHost: services.Plugins,
		enabled:    services.PluginEnabled,
	})
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.function_handler_failed", "app.New", "build_function_handler", err)
		return nil, err
	}

	// Fail fast at boot if any function RPC was registered without an explicit
	// permission policy (WithPermission/WithAllowAll), so authorization is never
	// accidental rather than declared (DEF-060).
	if err := adaptershttp.AssertFunctionRPCPolicies(funcRegistry); err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.function_rpc_policy_failed", "app.New", "assert_function_rpc_policies", err)
		return nil, err
	}
	if err := functions.AssertNoFunctionRPCCollisions(funcRegistry); err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "boot"), "server.boot.function_rpc_collision_failed", "app.New", "assert_function_rpc_collisions", err)
		return nil, err
	}
	return &coreHTTPHandlers{
		integrations: integrationsHandler,
		entity:       entityHandler,
		functions:    funcHandler,
	}, nil
}

type functionHandlerServices struct {
	pluginHost *pluginkit.Host
	enabled    pluginkit.EnablementReader
}

func buildFunctionHandler(
	repo repository.EntityRepository,
	registry *functions.Registry,
	services functionHandlerServices,
) (*adaptershttp.FunctionHandler, error) {
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo:       repo,
		Registry:   registry,
		PluginHost: services.pluginHost,
		Enabled:    services.enabled,
		Authz:      pluginkit.AuthorizationFromRegistry(services.pluginHost.Registry()),
	})
	if err != nil {
		return nil, fmt.Errorf("create function handler: %w", err)
	}
	return handler, nil
}
