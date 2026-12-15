package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type FunctionHandler struct {
	repo       repository.EntityRepository
	registry   *functions.Registry
	pluginHost *pluginkit.Host
	enabled    pluginkit.EnablementReader
	authz      plugincaps.AuthorizationPort
}

type FunctionHandlerDeps struct {
	Repo       repository.EntityRepository
	Registry   *functions.Registry
	PluginHost *pluginkit.Host
	Enabled    pluginkit.EnablementReader
	// Authz gates function RPC calls.
	Authz plugincaps.AuthorizationPort
}

// NewFunctionHandlerWithDeps creates a fully-wired handler.
// Returns an error if the mandatory Repo dependency is nil.
func NewFunctionHandlerWithDeps(deps FunctionHandlerDeps) (*FunctionHandler, error) {
	if deps.Repo == nil {
		return nil, fmt.Errorf("NewFunctionHandlerWithDeps: deps.Repo must not be nil")
	}
	if deps.Authz == nil {
		return nil, fmt.Errorf("NewFunctionHandlerWithDeps: deps.Authz must not be nil")
	}
	return &FunctionHandler{
		repo:       deps.Repo,
		registry:   deps.Registry,
		pluginHost: deps.PluginHost,
		enabled:    deps.Enabled,
		authz:      deps.Authz,
	}, nil
}

// IsReadOnly reports whether fn is a registered read-only function.
func (h *FunctionHandler) IsReadOnly(fn string) bool {
	return h.registry != nil && h.registry.IsReadOnly(fn)
}

func (h *FunctionHandler) Mount(r chi.Router) {
	r.Post("/{fn}", h.HandleInvoke)
}

func (h *FunctionHandler) Routes() http.Handler {
	r := chi.NewRouter()
	h.Mount(r)
	return r
}

// pluginNotEnabled is the answer for a function of an app that is turned off:
// the same plugin_not_enabled error the route and entity gates give, so the
// app shows the app's off state instead of a permission denial.
func pluginNotEnabled(owner string) *apperr.AppError {
	return apperr.ForbiddenWithCode(
		apperr.ErrCodePluginNotEnabled,
		fmt.Sprintf("plugin %q is not enabled for this tenant", owner),
	).WithDetails(map[string]any{"plugin_id": owner})
}

func (h *FunctionHandler) HandleInvoke(w http.ResponseWriter, r *http.Request) {
	ctx, span := observability.StartSpan(r.Context(), "function.invoke")
	defer span.End()

	var body map[string]any
	if err := platformhttp.DecodeJSONObject(r, &body); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	fnName := chi.URLParam(r, "fn")
	if fnName == "" {
		platformhttp.RespondError(w, r, apperr.BadRequest("missing function name"))
		return
	}
	if !platformhttp.IsValidFunctionName(fnName) {
		platformhttp.RespondError(w, r, apperr.BadRequest("invalid function name"))
		return
	}

	if h.pluginHost != nil {
		if owner, ok := h.pluginHost.FunctionOwner(fnName); ok {
			ctx = logging.WithModule(ctx, owner)
			r = r.WithContext(ctx)
			scope := tenant.FromContext(ctx)
			tenantID := scope.TenantID
			if tenantID == "" {
				// Empty tenant is legitimate for:
				// - platform super/setup admins acting cross-tenant
				// - public auth/signup routes (checkTenantHostAvailability, etc.)
				// Otherwise reject so a routing change can't reach a disabled plugin.
				if !scope.IsSuperAdmin() && !scope.IsSetupAdmin() &&
					!platformhttp.AllowsAuthPathWithoutTenant(r.URL.Path) &&
					!platformhttp.AllowsAuthFunctionWithoutTenant(fnName) {
					platformhttp.RespondError(w, r, apperr.Forbidden("tenant context required"))
					return
				}
			} else if cached, known := platformhttp.PluginEnablementFromContext(ctx, owner); known {
				if !cached {
					platformhttp.RespondError(w, r, pluginNotEnabled(owner))
					return
				}
			} else {
				on, err := h.pluginHost.IsModuleEnabled(ctx, h.enabled, tenantID, owner)
				if err != nil {
					platformhttp.RespondError(w, r, apperr.ToHTTPError(err))
					return
				}
				ctx = platformhttp.WithPluginEnablementResult(ctx, owner, on)
				r = r.WithContext(ctx)
				if !on {
					platformhttp.RespondError(w, r, pluginNotEnabled(owner))
					return
				}
			}
		}
	}
	if logging.ModuleFromContext(ctx) == "" {
		ctx = logging.WithModule(ctx, "functions")
		r = r.WithContext(ctx)
	}

	if err := ensureFunctionPermission(ctx, h.authz, h.registry, fnName); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	span.SetAttributes(attribute.String("function", fnName))

	if h.registry != nil && h.registry.Has(fnName) {
		logging.SetRequestLogTarget(r.Context(), "fn", fnName)
		raw, err := json.Marshal(body)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.BadRequest("invalid request body"))
			return
		}
		result, err := h.registry.Dispatch(ctx, fnName, raw)
		if err != nil {
			platformhttp.RespondError(w, r, apperr.ToHTTPError(err))
			return
		}

		status := http.StatusOK
		if si, ok := result.(functions.SuccessIndicator); ok && !si.IsSuccess() {
			status = http.StatusBadRequest
		} else if m, ok := result.(map[string]any); ok {
			if success, ok := m["success"].(bool); ok && !success {
				status = http.StatusBadRequest
			}
		}

		platformhttp.RespondJSON(w, status, result)
		return
	}

	platformhttp.RespondError(w, r, apperr.BadRequest(fmt.Sprintf("function %q is not registered", fnName)))
}
