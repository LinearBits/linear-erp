package app

import (
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/commands"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/symmetry"
)

func registerModulesAndFunctions(
	deps pluginkit.ServiceDeps,
	services *ModuleServices,
) (*ModuleRegistry, *functions.Registry, error) {
	funcRegistry := functions.NewRegistry()
	moduleRegistry := NewModuleRegistry()
	// All core and external modules are now registered via the pluggable provider pattern.
	// Modules use init() to register themselves with the global registry.
	regCtx := logging.RootContext("server", "modules")

	// No init-order constraint here: any provider that depends on another
	// module's extension (e.g. system on auth) resolves it lazily via that
	// module's EnsureExtension-style memoized accessor, so registration order
	// no longer matters.

	// Every registered module is constructed; tenant enablement gates access at
	// request time. A provider returning a nil Module is a wiring bug, so fail
	// startup instead of silently dropping the feature.
	for i, entry := range pluginkit.GetNamedRegisteredProviders() {
		start := time.Now()
		logging.InfraEvent(
			regCtx, slog.LevelDebug, "server.modules.provider_starting",
			slog.Int("provider_index", i),
			slog.String("module", entry.ID),
		)
		moduleDeps := deps
		moduleDeps.Registry = pluginkit.ForPlugin(deps.Registry, entry.ID)
		m := entry.Provider(moduleDeps, services)
		if m == nil {
			logging.InfraEvent(
				regCtx, slog.LevelError, "server.modules.provider_returned_nil",
				slog.Int("provider_index", i),
				slog.String("module", entry.ID),
			)
			return nil, nil, fmt.Errorf(
				"module provider %q at index %d returned nil Module (wiring bug: missing dependency or extension?)",
				entry.ID, i,
			)
		}
		moduleRegistry.Register(m)
		logging.InfraEvent(
			logging.RootContext(m.Name(), "module_provider"), slog.LevelInfo, "server.modules.provider_registered",
			slog.Int("provider_index", i),
			slog.String("module", m.Name()),
			slog.String("elapsed", time.Since(start).String()),
		)
	}

	// Invoke registration hooks in plugin dependency order (item 8). The plugin
	// host computes a topological order over plugin IDs; a module's Name()
	// matches its plugin manifest ID, so we can run dependency-ordered init.
	// Modules with no matching plugin ID (or when no host is available) fall
	// back to a stable, sorted-by-name order so registration is always
	// deterministic regardless of map/registration iteration order.
	svcRegistry := deps.Registry
	cmdBus := commands.NewStandardBus(commands.StandardBusConfig{
		Wire: commands.WireDeps{
			Registry: svcRegistry,
		},
		Middleware: commands.StandardMiddlewareConfig{
			Audit:    deps.Audit,
			Registry: svcRegistry,
			Redis:    deps.Redis,
		},
	})
	var allowCommand func(string) bool
	if services != nil && services.Plugins != nil {
		host := services.Plugins
		allowCommand = func(fnName string) bool {
			_, ok := host.FunctionOwner(fnName)
			return ok
		}
	}
	commands.AttachFilteredToRegistry(funcRegistry, cmdBus, allowCommand)

	for _, m := range orderedModules(moduleRegistry.modules, services.Plugins) {
		if err := runModuleRegistrationHook(m.Name(), "RegisterFunctions", func() {
			m.RegisterFunctions(funcRegistry)
		}); err != nil {
			logging.InfraEvent(
				regCtx, slog.LevelError, "server.modules.registration_hook_failed",
				logging.ErrorAttr(err),
				slog.String("module", m.Name()),
				slog.String("hook", "RegisterFunctions"),
				slog.String(logging.FieldFailureLocation, "app.registerModulesAndFunctions"),
				slog.String(logging.FieldFailureStep, "register_functions"),
			)
			return nil, nil, err
		}
		if err := runModuleRegistrationHook(m.Name(), "RegisterSubscribers", func() {
			m.RegisterSubscribers(deps.EventBus)
		}); err != nil {
			logging.InfraEvent(
				regCtx, slog.LevelError, "server.modules.registration_hook_failed",
				logging.ErrorAttr(err),
				slog.String("module", m.Name()),
				slog.String("hook", "RegisterSubscribers"),
				slog.String(logging.FieldFailureLocation, "app.registerModulesAndFunctions"),
				slog.String(logging.FieldFailureStep, "register_subscribers"),
			)
			return nil, nil, err
		}
	}
	if err := registerRecordHooks(deps.Extensions, moduleRegistry.modules, services.Plugins); err != nil {
		return nil, nil, err
	}
	RegisterCrossStackFunctions(funcRegistry)
	for _, m := range orderedModules(moduleRegistry.modules, services.Plugins) {
		if cr, ok := m.(pluginkit.CapabilityRegistrar); ok {
			if err := runModuleRegistrationHook(m.Name(), "RegisterCapabilities", func() {
				cr.RegisterCapabilities(deps.Registry, services)
			}); err != nil {
				logging.InfraEvent(
					regCtx, slog.LevelError, "server.modules.registration_hook_failed",
					logging.ErrorAttr(err),
					slog.String("module", m.Name()),
					slog.String("hook", "RegisterCapabilities"),
					slog.String(logging.FieldFailureLocation, "app.registerModulesAndFunctions"),
					slog.String(logging.FieldFailureStep, "register_capabilities"),
				)
				return nil, nil, err
			}
		}
	}

	// Run symmetry validator after all capabilities are registered.
	if services.Plugins != nil {
		report := symmetry.MustValidate(services.Plugins, deps.Registry)
		if !report.OK() {
			logging.InfraEvent(
				logging.RootContext("platform", "boot"),
				slog.LevelError, "server.symmetry.validation_failed",
				slog.String("module", "platform.app"),
				slog.String("operation", "validate_symmetry"),
				slog.String("failure_location", "platform.app.registerModulesAndFunctions"),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
				slog.String("report", report.Error()),
			)
			return nil, nil, fmt.Errorf("boot-time symmetry check failed:\n%s", report.Error())
		}
	}

	return moduleRegistry, funcRegistry, nil
}

// registerRecordHooks takes the hooks of every module whose manifest extends
// another module's records. A module without a manifest cannot have any.
func registerRecordHooks(registry *extensions.Registry, modules []pluginkit.Module, host *pluginkit.Host) error {
	for _, m := range modules {
		var hooks []extensions.Hook
		if extender, ok := m.(pluginkit.RecordExtender); ok {
			hooks = extender.RecordHooks()
		}
		var declared []extensions.Declaration
		if host != nil {
			manifest, _ := host.Get(m.Name())
			declared = manifest.Extends
		}
		if len(hooks) == 0 && len(declared) == 0 {
			continue
		}
		if err := registry.Register(m.Name(), declared, hooks); err != nil {
			return err
		}
	}
	return nil
}

// orderedModules returns the modules sorted into a deterministic, dependency-
// aware order for registration. When a plugin host is available, modules whose
// Name() matches a plugin ID are emitted first in the host's topological
// (dependency-first) order; any remaining modules — those not represented in
// the plugin graph — follow in stable, name-sorted order. With no host, all
// modules are emitted in name-sorted order. This guarantees registration is
// never dependent on Go map / init() ordering.
func orderedModules(modules []pluginkit.Module, host *pluginkit.Host) []pluginkit.Module {
	byName := make(map[string][]pluginkit.Module, len(modules))
	names := make([]string, 0, len(modules))
	for _, m := range modules {
		n := m.Name()
		if _, seen := byName[n]; !seen {
			names = append(names, n)
		}
		byName[n] = append(byName[n], m)
	}

	ordered := make([]pluginkit.Module, 0, len(modules))
	emitted := make(map[string]struct{}, len(modules))

	if host != nil {
		for _, id := range host.Order() {
			if ms, ok := byName[id]; ok {
				ordered = append(ordered, ms...)
				emitted[id] = struct{}{}
			}
		}
	}

	// Stable fallback for modules not present in the plugin dependency graph.
	remaining := make([]string, 0, len(names))
	for _, n := range names {
		if _, done := emitted[n]; !done {
			remaining = append(remaining, n)
		}
	}
	sort.Strings(remaining)
	for _, n := range remaining {
		ordered = append(ordered, byName[n]...)
	}
	return ordered
}

// runModuleRegistrationHook isolates per-module registration panics so one
// misconfigured module cannot abort the entire boot wiring loop without a clear error.
func runModuleRegistrationHook(moduleName, hook string, fn func()) (err error) {
	ctx := logging.RootContext(moduleName, "module_registration")
	start := time.Now()
	logging.InfraEvent(
		ctx, slog.LevelDebug, "server.module.registration_hook_starting",
		slog.String("module", moduleName),
		slog.String("hook", hook),
	)
	defer func() {
		if r := recover(); r != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "server.module.registration_hook_panicked",
				slog.String("module", moduleName),
				slog.String("hook", hook),
				slog.Any("panic", r),
				slog.String("elapsed", time.Since(start).String()),
			)
			err = fmt.Errorf("module %q %s panicked: %v", moduleName, hook, r)
			return
		}
		logging.InfraEvent(
			ctx, slog.LevelDebug, "server.module.registration_hook_completed",
			slog.String("module", moduleName),
			slog.String("hook", hook),
			slog.String("elapsed", time.Since(start).String()),
		)
	}()
	fn()
	return
}
