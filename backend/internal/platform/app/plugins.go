package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenantmodules"
)

// tenantModuleReader implements pluginkit.EnablementReader over the tenant_modules
// and modules tables, mapping a tenant to the set of enabled plugin IDs
// (modules.code).
//
// Tenant defaults and company overrides are stored separately in tenant_modules.
type tenantModuleReader struct{ pool db.Pool }

func newTenantModuleReader(pool db.Pool) pluginkit.EnablementReader {
	if pool == nil {
		return nil
	}
	return &tenantModuleReader{pool: pool}
}

func (r *tenantModuleReader) EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error) {
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("tenant enablement reader: database pool not configured")
	}
	return queryEnabledPlugins(asTenant(ctx, tenantID), r.connection(ctx, tenantID), tenantID)
}

// queryEnabledPlugins reads a tenant's stored enablement map from tenant_modules.
// It accepts any db.DBTX so the toggle handler can run the same authoritative
// read inside its transaction (under the per-tenant advisory lock) instead of
// validating against a possibly stale cached snapshot.
func queryEnabledPlugins(ctx context.Context, q db.DBTX, tenantID string) (map[string]bool, error) {
	return tenantmodules.Enabled(ctx, q, tenantID)
}

func (r *tenantModuleReader) CompanyEnabledPlugins(ctx context.Context, tenantID, companyID string) (map[string]bool, error) {
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("company enablement reader: database pool not configured")
	}
	return queryCompanyEnabledPlugins(asTenant(ctx, tenantID), r.connection(ctx, tenantID), tenantID, companyID)
}

// connection is what the switches of a tenant are read on: the transaction of
// the one who asks when it is of that tenant. A write that held its connection
// and waited for another could wait for writes that do the same.
func (r *tenantModuleReader) connection(ctx context.Context, tenantID string) db.DBTX {
	if tenant.FromContext(ctx).TenantID == tenantID {
		return db.Querier(ctx, r.pool)
	}
	return r.pool
}

// asTenant reads as the tenant asked about, whoever asks. Row-level security
// shows a caller without a tenant (a job) no switch at all, which means every
// app by its default, and the answer is kept for the tenant's own requests too.
func asTenant(ctx context.Context, tenantID string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
}

func queryCompanyEnabledPlugins(ctx context.Context, q db.DBTX, tenantID, companyID string) (map[string]bool, error) {
	return tenantmodules.CompanyEnabled(ctx, q, tenantID, companyID)
}

// bootstrapPlugins resolves every registered plugin manifest into a validated
// host, registers each plugin's declared entities with the global entity
// registry, and logs the resolved startup order.
func bootstrapPlugins(ctx context.Context, pool db.Pool) (*pluginkit.Host, pluginkit.EnablementReader, error) {
	return bootstrapPluginsWithRegistryAndEntities(ctx, pool, pluginkit.DefaultRegistry(), entityregistry.DefaultRegistry())
}

func bootstrapPluginsWithRegistryAndEntities(
	ctx context.Context,
	pool db.Pool,
	registry *pluginkit.Registry,
	entityRegistry *entityregistry.Registry,
) (*pluginkit.Host, pluginkit.EnablementReader, error) {
	if ctx == nil {
		ctx = logging.RootContext("server", "plugins")
	} else {
		ctx = logging.WithOperation(ctx, "server", "plugins")
	}
	if registry == nil {
		registry = pluginkit.DefaultRegistry()
	}
	if entityRegistry == nil {
		entityRegistry = entityregistry.DefaultRegistry()
	}

	host, err := pluginkit.NewHost(registry.All())
	if err != nil {
		logging.LogInfraFailure(ctx, "server.plugins.host_bootstrap_failed", "app.bootstrapPluginsWithRegistryAndEntities", "new_host", err)
		return nil, nil, err
	}

	entitywire.ManifestEntitiesInto(host.Manifests(), entityRegistry)

	// A5: Synchronize registered plugin manifests with the database modules table.
	// A single upsert per plugin replaces the old SELECT-EXISTS+INSERT/UPDATE pair,
	// halving the startup round trips from O(2n) to O(n).
	//
	// Upsert failures are accumulated and returned rather than swallowed: a
	// divergent catalogue (e.g. a unique-constraint clash or a dropped column)
	// must fail startup loudly instead of leaving the DB silently out of sync.
	// A single failed sync blocks startup entirely, ensuring the manifest catalogue
	// matches the DB row set.
	if pool != nil {
		syncCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := syncPluginManifestsToDB(syncCtx, pool, host.Manifests()); err != nil {
			logging.LogInfraFailure(ctx, "server.plugins.manifest_sync_failed", "app.bootstrapPluginsWithRegistryAndEntities", "sync_manifests_to_db", err)
			return nil, nil, fmt.Errorf("bootstrap plugins: %w", err)
		}
	}

	// be-flag-column-parity-unvalidated: after syncing manifests to DB, cross-check that
	// each entity's PolicyFlags are backed by the expected table columns. Missing columns
	// surface as structured warnings rather than startup failures so the gate stays
	// conservative without blocking deploys when migrations run after the binary update.
	if pool != nil {
		validateEntityFlagColumnParity(ctx, pool, host.Manifests())
	}

	// A4: Empty stub manifests must not contribute noise or load times. Non-core
	// manifests with zero routes, functions, entities, or capabilities are treated
	// as stubs and logged for the operator to review.
	emptyStubs := emptyStubManifestIDs(host.Manifests())
	if len(emptyStubs) > 0 {
		logging.InfraEvent(
			logging.RootContext("server", "plugins"), slog.LevelInfo,
			"server.plugins.empty_stub_manifests_detected",
			slog.Int("count", len(emptyStubs)),
			slog.Any("plugins", emptyStubs),
			slog.String("note", "stubs contribute no functionality; consider deleting or populating with routes/entities"),
		)
	}

	observability.InitPostHog()
	logging.InfraEvent(
		ctx, slog.LevelDebug, "server.plugins.registered",
		slog.Any("order", host.Order()),
	)
	// GAP-134: emit one structured summary listing every registered plugin so
	// the boot sequence stays auditable without repeating identical log names.
	loadedPlugins := pluginLoadSummaries(host.Manifests())
	logging.InfraEvent(ctx, slog.LevelInfo, "server.plugins.loaded",
		slog.Int("count", len(loadedPlugins)),
		slog.Any("plugins", loadedPlugins),
	)
	observability.CapturePostHogEvent(ctx, "server", "plugin_boot_loaded", map[string]any{
		"plugin_count": len(loadedPlugins),
		"plugins":      loadedPlugins,
	})

	// be-configschema-not-validated-at-boot: validate required ConfigSchema fields at boot.
	// Fail startup loudly if a required env-var key is absent so mis-configured plugins
	// are caught before they silently misbehave under load.
	if missingConfigs := missingRequiredConfigFields(host.Manifests(), os.Getenv); len(missingConfigs) > 0 {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "server.plugins.required_config_missing",
			slog.Int("count", len(missingConfigs)),
			slog.Any("missing_configs", missingConfigs),
			slog.String(logging.FieldFailureLocation, "app.bootstrapPluginsWithRegistryAndEntities"),
			slog.String(logging.FieldFailureStep, "validate_required_config"),
		)
		return nil, nil, fmt.Errorf("bootstrap plugins: required config fields missing: %v", missingConfigs)
	}

	// Emit one ERROR per plugin that failed to register (silently dropped otherwise).
	// A dropped plugin (duplicate ID / route or function collision / invalid
	// manifest) is absent from the Host, so the coarse PluginGatingMiddleware can no
	// longer resolve its routes and would let them through ungated (fail-open). Such
	// a collision is a developer/config error — abort boot rather than silently
	// degrading enablement enforcement. (Empty stubs register successfully and are
	// handled above, so a non-zero failed count is a clean, non-noisy signal.)
	if n := registry.LogFailed(ctx); n > 0 {
		return nil, nil, failedPluginRegistrationError(ctx, n, registry.Failed())
	}

	if routeProblems := pluginkit.ValidateManifestRouteOwnership(host); len(routeProblems) > 0 {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.plugins.route_ownership_drift",
			slog.Int("count", len(routeProblems)),
			slog.Any("problems", routeProblems),
			slog.String(logging.FieldFailureLocation, "app.bootstrapPluginsWithRegistryAndEntities"),
			slog.String(logging.FieldFailureStep, "validate_route_ownership"),
		)
		return nil, nil, fmt.Errorf("bootstrap plugins: manifest route ownership drift (%d): %v", len(routeProblems), routeProblems)
	}

	if publicProblems := validatePublicRouteReconciliation(host); len(publicProblems) > 0 {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "server.plugins.public_route_reconciliation",
			slog.Int("count", len(publicProblems)),
			slog.Any("problems", publicProblems),
		)
	}

	// Cross-check the entity support/behavior/table registries for silent drift so
	// a misconfigured entity surfaces at boot rather than as a runtime 500/reject.
	// Skip when wiring into an isolated registry (tests/alternate composition roots).
	if problems := defaultEntityRegistryDriftProblems(entityRegistry); len(problems) > 0 {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.plugins.entity_registry_drift",
			slog.Int("count", len(problems)),
			slog.Any("problems", problems),
			slog.String(logging.FieldFailureLocation, "app.bootstrapPluginsWithRegistryAndEntities"),
			slog.String(logging.FieldFailureStep, "validate_entity_registry_drift"),
		)
		return nil, nil, fmt.Errorf("bootstrap plugins: entity registry drift (%d problem(s)): %v", len(problems), problems)
	}

	// Wrap the tenant_modules reader in a short-TTL per-tenant cache so the outer
	// PluginGatingMiddleware and the inner per-mount PluginGateMiddleware share one
	// cached enablement set instead of issuing a tenant_modules JOIN per request.
	// Writers (plugin toggle) must call Invalidate to avoid up-to-TTL staleness.
	reader := pluginkit.NewCachingEnablementReader(newTenantModuleReader(pool), 0)
	if reader == nil {
		return host, nil, nil
	}
	return host, reader, nil
}

// BootstrapPluginsForTest wires manifest entities into entitypolicy support registry.
// Exported for cross-package contract tests that assert registry coverage after bootstrap.
func BootstrapPluginsForTest() error {
	_, _, err := bootstrapPlugins(context.TODO(), nil)
	return err
}

func BootstrapPluginHostForTest(pool db.Pool) (*pluginkit.Host, pluginkit.EnablementReader, error) {
	return bootstrapPlugins(context.TODO(), pool)
}

// PluginGatingMiddleware is the COARSE, outer enablement gate. Mounted once on
// the request pipeline, it resolves the owning plugin for the request path via
// host.RouteOwner and rejects the request if that plugin is disabled for the
// tenant. It is deliberately path-prefix based and runs before routing.
//
// A6: Both host and enabled reader must be non-nil after bootstrap, or plugin
// gating is silently disabled (a security gap). If nil, the gate panics rather
// than silently accepting all requests.
//
// It is one half of an intentional defense-in-depth pair: each plugin's routes
// are ALSO wrapped at mount time with the precise inner PluginGateMiddleware
// (platform/http/plugin_middleware.go), which gates by the plugin ID bound to
// that specific mount rather than by URL-prefix matching. Keep both — the outer
// gate catches paths before they reach a router, the inner gate is exact and
// survives any future route-prefix overlap. Removing either weakens the gate.
