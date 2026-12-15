package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func PluginGatingMiddleware(host *pluginkit.Host, enabled pluginkit.EnablementReader) func(http.Handler) http.Handler {
	if host == nil || enabled == nil {
		logging.InfraEvent(
			logging.RootContext("server", "plugin_gate"),
			slog.LevelError,
			"server.plugins.middleware.bootstrap_incomplete",
			slog.Bool("host_nil", host == nil),
			slog.Bool("enabled_nil", enabled == nil),
			slog.String(logging.FieldFailureLocation, "app.PluginGatingMiddleware"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		panic(fmt.Sprintf("PluginGatingMiddleware requires non-nil host and enabled reader; host=%v enabled=%v",
			host != nil, enabled != nil))
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			tenantID := tenant.FromContext(ctx).TenantID
			if tenantID == "" {
				// FAIL-OPEN by design: base-domain / IP / reserved-host requests carry
				// no tenant, so there is nothing to gate here. NOTE this means the
				// coarse gate does NOT enforce plugin enablement for host-resolved
				// PUBLIC routes that derive their target tenant from a path param AFTER
				// routing (e.g. the workflow trigger /workflow/trigger/{org}/...). Such
				// a route must carry its own auth boundary AND, if it belongs to a
				// disable-able plugin, perform a handler-level host.IsEnabled check
				// after it resolves the tenant. See the workflow trigger/bot/ws handlers.
				next.ServeHTTP(w, r)
				return
			}

			// The module path, e.g. "/pos/init".
			normalizedPath := StripAPIPrefix(r.URL.Path)

			if owner, ok := host.RouteOwner(normalizedPath); ok {
				on, err := host.IsModuleEnabled(ctx, enabled, tenantID, owner)
				if err != nil {
					platformhttp.RespondError(w, r, apperr.ToHTTPError(err))
					return
				}
				ctx = platformhttp.WithPluginEnablementResult(ctx, owner, on)
				r = r.WithContext(ctx)
				if !on {
					observability.RecordPluginGate(owner, "denied")
					// Same error as the entity and per-mount gates, so the app can
					// tell "this app is off" from a permission denial.
					platformhttp.RespondError(w, r, apperr.ForbiddenWithCode(
						apperr.ErrCodePluginNotEnabled,
						fmt.Sprintf("plugin %q is not enabled for this tenant", owner),
					).WithDetails(map[string]any{"plugin_id": owner}))
					return
				}
				observability.RecordPluginGate(owner, "allowed")
			}

			next.ServeHTTP(w, r)
		})
	}
}

// StripAPIPrefix strips the "/api/v1" prefix, leaving the module path.
func StripAPIPrefix(path string) string {
	const apiPrefix = "/api/v1"
	// Segment-exact prefix check: "/api/v10/x" must NOT match "/api/v1".
	if strings.HasPrefix(path, apiPrefix) && (len(path) == len(apiPrefix) || path[len(apiPrefix)] == '/') {
		return path[len(apiPrefix):]
	}
	return path
}
