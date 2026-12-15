package app

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func mountsPluginRoutesAtAPIRoot(m pluginkit.Manifest) bool {
	if m.Core {
		return true
	}
	// MountAtRoot lets any plugin (incl. third-party) opt into mounting its
	// routes at the /api/v1 root instead of the /plugins/{id} namespace.
	return m.MountAtRoot
}

func mountFeatureModuleRoutes(r chi.Router, d *authenticatedRouteDeps) error {
	modules := orderedModules(d.moduleRegistry.modules, d.pluginHost)
	var mountErr error
	for _, m := range modules {
		p, ok := m.(pluginkit.Plugin)
		if !ok {
			// Only pluginkit.Plugin modules are mounted: the manifest supplies the
			// mount namespace and the enablement gate. A plain pluginkit.Module
			// here would have its RegisterRoutes silently skipped — surface that
			// loudly so a module missing its Manifest() is a visible wiring bug,
			// not an unexplained 404.
			logging.InfraEvent(
				logging.RootContext("server", "route_mount"),
				slog.LevelWarn,
				"server.plugins.route_manifest_missing",
				slog.String("module", m.Name()),
				slog.String("fix", "implement pluginkit.Plugin (Manifest()) or register via entityplugin"),
				slog.String(logging.FieldFailureLocation, "app.mountFeatureModuleRoutes"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			)
			continue
		}
		manifest := p.Manifest()
		if mountsPluginRoutesAtAPIRoot(manifest) {
			if err := mountRootPluginRoutes(r, d, m, manifest); err != nil {
				return err
			}
			continue
		}
		// Third-party or new plugins are namespaced and strictly gated.
		// chi invokes the callback immediately, so a mount error is visible
		// before this function returns.
		r.Route("/plugins/"+manifest.ID, func(sub chi.Router) {
			if mountErr != nil {
				return
			}
			sub.Use(platformhttp.PluginContextMiddleware(manifest.ID))
			sub.Use(platformhttp.PluginGateMiddleware(d.pluginHost, d.pluginEnablementReader, manifest.ID))
			mountErr = runModuleMountHook(m.Name(), "RegisterRoutes", "authenticated", "/plugins/"+manifest.ID, func() {
				m.RegisterRoutes(sub)
			})
		})
		if mountErr != nil {
			return mountErr
		}
	}
	return nil
}

func mountRootPluginRoutes(r chi.Router, d *authenticatedRouteDeps, m Module, manifest pluginkit.Manifest) error {
	var mountErr error
	// Core plugins are always on; other API-root plugins stay tenant-gated.
	if manifest.Core {
		r.Group(func(sub chi.Router) {
			sub.Use(platformhttp.PluginContextMiddleware(manifest.ID))
			mountErr = runModuleMountHook(m.Name(), "RegisterRoutes", "authenticated", "/api/v1", func() {
				m.RegisterRoutes(sub)
			})
		})
		return mountErr
	}
	r.Group(func(sub chi.Router) {
		sub.Use(platformhttp.PluginContextMiddleware(manifest.ID))
		sub.Use(platformhttp.PluginGateMiddleware(d.pluginHost, d.pluginEnablementReader, manifest.ID))
		mountErr = runModuleMountHook(m.Name(), "RegisterRoutes", "authenticated", "/api/v1", func() {
			m.RegisterRoutes(sub)
		})
	})
	return mountErr
}

func runModuleMountHook(moduleName, hook, scope, mountPrefix string, fn func()) error {
	ctx := logging.RootContext(moduleName, "route_mount")
	start := time.Now()
	logging.InfraEvent(
		ctx, slog.LevelDebug, "server.module.routes_mounting",
		slog.String("module", moduleName),
		slog.String("hook", hook),
		slog.String("route_scope", scope),
		slog.String("mount_prefix", mountPrefix),
	)
	if err := runModuleRegistrationHook(moduleName, hook, fn); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.module.routes_mount_failed",
			slog.String("module", moduleName),
			slog.String("hook", hook),
			slog.String("route_scope", scope),
			slog.String("mount_prefix", mountPrefix),
			slog.String("elapsed", time.Since(start).String()),
			logging.ErrorAttr(err),
		)
		return fmt.Errorf("mount %s %s: %w", moduleName, hook, err)
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "server.module.routes_mounted",
		slog.String("module", moduleName),
		slog.String("hook", hook),
		slog.String("route_scope", scope),
		slog.String("mount_prefix", mountPrefix),
		slog.String("elapsed", time.Since(start).String()),
	)
	return nil
}
