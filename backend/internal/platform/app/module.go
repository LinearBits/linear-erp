package app

import (
	"context"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"

	// Suite profile aggregator — compiles kernel + selected domain suites
	// (default: all 7 suites; pass -tags "erp_custom erp_<suite>" to subset).
	_ "github.com/LinearBits/linear-erp/internal/suites/profile"

	_ "github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Module is the self-registration interface every feature module implements.
// We use the definition from appdeps to avoid circular dependencies.
type Module = pluginkit.Module

// ModuleServices holds wired domain services produced during bootstrap.
// Domain services bind via pluginkit.BindModuleService into the overflow map
// and resolve via GetExtension / plugincaps — no typed hot-path fields.
type ModuleServices struct {
	Deps pluginkit.ServiceDeps

	// Plugins is the validated plugin host (dependency order, capability graph,
	// catalogue). PluginEnabled answers per-tenant enablement from tenant_modules.
	Plugins       *pluginkit.Host
	PluginEnabled pluginkit.EnablementReader

	// ServiceRegistry enables runtime capability resolution, breaking module→module
	// import cycles. Modules register their provided services during bootstrap,
	// and resolve cross-module dependencies at runtime via capability names.
	ServiceRegistry pluginkit.ServiceRegistry
	CRUDRegistry    *crud.ServiceRegistry
	EntityRegistry  *entityregistry.Registry
	PluginRegistry  *pluginkit.Registry

	// Extensions holds dynamically registered services from BindModuleService
	// and Cap* overflow registrations.
	mu         sync.RWMutex
	extensions map[string]any

	// ExtensionRegistry manages dynamic interception and provider plugin slots.
	ExtensionRegistry extensions.Registry
}

// builtinModuleServiceBindings is intentionally empty: all domain services
// (auth, catalog, sales, inventory, finance, pos, test, system) land in the
// overflow map via RegisterExtension so composition-root typed coupling stays
// at zero. Keys remain documented on pluginkit.ModuleService* constants.
var builtinModuleServiceBindings = map[string]moduleServiceBinding{}

type moduleServiceBinding struct {
	set func(*ModuleServices, any)
	get func(*ModuleServices) any
}

// RegisterExtension registers a named service. For builtin ModuleService* keys
// (auth, sales, inventory, …) the value is written directly to the corresponding
// typed field. Prefer pluginkit.BindModuleService for those. Cap* capability
// keys (e.g. plugincaps.CapFinancePost) fall through to the overflow map so
// plugin-published ports remain accessible via GetExtension.
func (m *ModuleServices) RegisterExtension(name string, svc any) {
	if binding, ok := builtinModuleServiceBindings[name]; ok {
		binding.set(m, svc)
		return
	}
	// Non-service keys (e.g. pluginkit.Cap* capability strings) go into the
	// overflow map so plugin-published ports remain accessible via GetExtension.
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.extensions == nil {
		m.extensions = make(map[string]any)
	}
	m.extensions[name] = svc
}

// GetServiceRegistry returns the registry for capability-based DI.
func (m *ModuleServices) GetServiceRegistry() any {
	return m.ServiceRegistry
}

// GetExtensionRegistry returns the registry for invoking plugin extension slots.
func (m *ModuleServices) GetExtensionRegistry() extensions.Registry {
	return m.ExtensionRegistry
}

// GetExtension retrieves a named service. Built-in service names are served from
// typed fields (no lock, no map allocation). Unknown names fall through to the
// overflow map which holds capability-port registrations from plugins.
func (m *ModuleServices) GetExtension(name string) (any, bool) {
	if binding, ok := builtinModuleServiceBindings[name]; ok {
		return presentModuleService(binding.get(m))
	}
	// Fall through to overflow map for capability keys and plugin-registered ports.
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.extensions == nil {
		return nil, false
	}
	ext, ok := m.extensions[name]
	return ext, ok
}

func presentModuleService(v any) (any, bool) {
	if v == nil {
		return nil, false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if rv.IsNil() {
			return nil, false
		}
	}
	return v, true
}

// ModuleRegistry holds registered [Module] instances for route/function iteration only.
type ModuleRegistry struct {
	modules []Module
}

// NewModuleRegistry creates an empty module registry.
func NewModuleRegistry() *ModuleRegistry {
	return &ModuleRegistry{}
}

// Register adds a module to the registry.
func (r *ModuleRegistry) Register(m Module) {
	if m == nil {
		return
	}
	r.modules = append(r.modules, m)
	ctx := logging.RootContext(m.Name(), "module_registry")
	logging.InfraEvent(
		ctx, slog.LevelInfo, "server.module.registered",
		slog.String("module", m.Name()),
		slog.Int("module_count", len(r.modules)),
	)
}

// Names returns the names of all registered modules.
func (r *ModuleRegistry) Names() []string {
	names := make([]string, len(r.modules))
	for i, m := range r.modules {
		names[i] = m.Name()
	}
	return names
}

// Modules returns the registered modules in registration order. Used by the
// graceful-shutdown sequence to enumerate modules implementing
// [pluginkit.Shutdowner] (in reverse) before infrastructure closers run.
func (r *ModuleRegistry) Modules() []Module {
	out := make([]Module, len(r.modules))
	copy(out, r.modules)
	return out
}

// startBackgroundModules calls StartBackground on every registered module that
// implements [pluginkit.BackgroundStarter], in registration order.
func (r *ModuleRegistry) startBackgroundModules(ctx context.Context) {
	if r == nil {
		return
	}
	bgCtx := logging.WithOperation(ctx, "server", "module_background_start")
	for _, m := range r.modules {
		bs, ok := m.(pluginkit.BackgroundStarter)
		if !ok {
			logging.InfraEvent(
				logging.WithModule(bgCtx, m.Name()), slog.LevelDebug, "server.module.background_not_configured",
				slog.String("module", m.Name()),
			)
			continue
		}
		moduleCtx := logging.WithModule(bgCtx, m.Name())
		start := time.Now()
		logging.InfraEvent(
			moduleCtx, slog.LevelInfo, "server.module.background_starting",
			slog.String("module", m.Name()),
		)
		bs.StartBackground(moduleCtx)
		logging.InfraEvent(
			moduleCtx, slog.LevelInfo, "server.module.background_started",
			slog.String("module", m.Name()),
			slog.String("elapsed", time.Since(start).String()),
		)
	}
}

// shutdownModules calls Shutdown on every registered module that implements
// [pluginkit.Shutdowner], in REVERSE registration (dependency) order, so that
// dependents tear down before their dependencies. Failures are logged and do
// not abort the remaining shutdowns. The supplied ctx (and its deadline) is
// honored: a module's Shutdown is skipped once ctx is done.
func (r *ModuleRegistry) shutdownModules(ctx context.Context) {
	if r == nil {
		return
	}
	sdCtx := logging.WithOperation(ctx, "server", "module_shutdown")
	for i := len(r.modules) - 1; i >= 0; i-- {
		m := r.modules[i]
		sd, ok := m.(pluginkit.Shutdowner)
		if !ok {
			logging.InfraEvent(
				logging.WithModule(sdCtx, m.Name()), slog.LevelDebug, "server.module.shutdown_not_configured",
				slog.String("module", m.Name()),
			)
			continue
		}
		if err := ctx.Err(); err != nil {
			logging.InfraEvent(
				logging.WithModule(sdCtx, m.Name()), slog.LevelWarn, "server.module.shutdown_deadline_exceeded",
				slog.String("module", m.Name()),
				logging.ErrorAttr(err),
			)
			return
		}
		start := time.Now()
		moduleCtx := logging.WithModule(sdCtx, m.Name())
		logging.InfraEvent(
			moduleCtx, slog.LevelInfo, "server.module.shutting_down",
			slog.String("module", m.Name()),
		)
		if err := runBounded(moduleCtx, sd.Shutdown); err != nil {
			logging.InfraEvent(
				moduleCtx, slog.LevelWarn, "server.module.shutdown_failed",
				slog.String("module", m.Name()),
				logging.ErrorAttr(err),
				slog.String("elapsed", time.Since(start).String()),
			)
			continue
		}
		logging.InfraEvent(
			moduleCtx, slog.LevelInfo, "server.module.shutdown",
			slog.String("module", m.Name()),
			slog.String("elapsed", time.Since(start).String()),
		)
	}
}
