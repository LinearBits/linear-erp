package http

import (
	"context"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type pluginContextKey struct{}

// PluginContext holds contextual information about the plugin executing the request.
type PluginContext struct {
	ID string
}

// PluginContextMiddleware injects the plugin ID into the request context.
// This allows downstream handlers and repositories to know which plugin is executing,
// enabling features like namespaced caching and isolated logging.
func PluginContextMiddleware(pluginID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), pluginContextKey{}, &PluginContext{ID: pluginID})
			ctx = logging.WithModule(ctx, pluginID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// PluginGateMiddleware enforces that a plugin is only accessible if it is enabled
// for the current tenant. It reads the TenantContext and checks with the PluginHost.
func PluginGateMiddleware(host *pluginkit.Host, reader pluginkit.EnablementReader, pluginID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			scope := tenant.FromContext(ctx)
			tenantID := scope.TenantID

			if tenantID == "" {
				// An empty tenant is only legitimate for platform super/setup
				// admins acting cross-tenant, for whom per-tenant enablement is
				// meaningless — same invariant as the function and entity gates.
				// Everyone else is rejected with an accurate error (previously
				// this fell through to IsEnabled(""), producing a misleading
				// "not enabled for your organization").
				if scope.IsSuperAdmin() || scope.IsSetupAdmin() {
					next.ServeHTTP(w, r)
					return
				}
				RespondError(w, r, apperr.Forbidden("tenant context required"))
				return
			}

			if cached, ok := PluginEnablementFromContext(ctx, pluginID); ok {
				if !cached {
					RespondError(w, r, apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled, "This plugin is not enabled for your organization").WithDetails(map[string]any{"plugin_id": pluginID}))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			enabled, err := host.IsModuleEnabled(ctx, reader, tenantID, pluginID)
			if err != nil {
				RespondError(w, r, apperr.Internal("Failed to check plugin enablement", err))
				return
			}

			if !enabled {
				RespondError(w, r, apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled, "This plugin is not enabled for your organization").WithDetails(map[string]any{"plugin_id": pluginID}))
				return
			}

			ctx = WithPluginEnablementResult(ctx, pluginID, true)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
