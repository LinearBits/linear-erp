package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PermissionChecker is the part of the authorization port the assistant
// needs: whether the caller in ctx holds a permission.
type PermissionChecker interface {
	CheckPermission(ctx context.Context, resource string, action string) error
}

// ERPAccess is how the assistant reads the ERP: registered read-only
// functions, run as the signed-in user. A function runs only when the
// functions API would run it for that user: its app is enabled for the
// workspace and the user holds the permission the function is registered
// with. Nothing here can write.
type ERPAccess struct {
	// Functions returns the host's function registry.
	Functions func() *functions.Registry
	// PluginEnabled reports whether a plugin is enabled for a tenant; nil
	// leaves functions ungated by app (unit tests).
	PluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	// Authz checks the caller's permissions.
	Authz PermissionChecker
	// Owners maps each function to the plugin whose manifest declares it; nil
	// reads the registered manifests.
	Owners func() map[string]string
}

func manifestFunctionOwners() map[string]string {
	owners := map[string]string{}
	for _, manifest := range pluginkit.All() {
		for _, fn := range manifest.Functions {
			owners[fn] = manifest.ID
		}
	}
	return owners
}

// withDefaults fills the owner index from the registered manifests, read once
// on first use (every module has registered its manifest by then).
func (a ERPAccess) withDefaults() ERPAccess {
	if a.Owners == nil {
		a.Owners = sync.OnceValue(manifestFunctionOwners)
	}
	return a
}

func (a ERPAccess) registry() *functions.Registry {
	if a.Functions == nil {
		return nil
	}
	return a.Functions()
}

// check reports why the caller in ctx may not run function, or nil.
func (a ERPAccess) check(ctx context.Context, function string) error {
	registry := a.registry()
	if registry == nil || !registry.Has(function) {
		return apperr.NotFoundMsg(fmt.Sprintf("ERP function %q is not available", function))
	}
	// The assistant reads. A function that is not declared read-only is never
	// run, whatever the caller may do.
	if !registry.IsReadOnly(function) {
		return apperr.Forbidden(function + " is not a read-only function")
	}
	policy, ok := registry.GetPermission(function)
	if !ok || (!policy.AllowAll && strings.TrimSpace(policy.Resource) == "") {
		return apperr.Forbidden(function + " declares no permission policy")
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" {
		return apperr.Forbidden("the assistant reads a workspace's data; none is in scope")
	}
	// Function RPCs list through repositories without the row scoping portal
	// customers rely on, so the functions API refuses them; so does this.
	if scope.IsCustomer() {
		return apperr.Forbidden("not allowed to run " + function)
	}
	owner := a.Owners()[function]
	if owner == "" {
		return apperr.Forbidden(function + " belongs to no app")
	}
	if a.PluginEnabled != nil {
		enabled, err := a.PluginEnabled(ctx, scope.TenantID, owner)
		if err != nil {
			return fmt.Errorf("check plugin %q: %w", owner, err)
		}
		if !enabled {
			return apperr.ForbiddenWithCode(apperr.ErrCodePluginNotEnabled,
				fmt.Sprintf("plugin %q is not enabled for this tenant", owner))
		}
	}
	if policy.AllowAll {
		return nil
	}
	if a.Authz == nil {
		return apperr.Forbidden("not allowed to run " + function)
	}
	if err := a.Authz.CheckPermission(ctx, policy.Resource, policy.Action); err != nil {
		return apperr.Forbidden(fmt.Sprintf("not allowed to run %s (needs %s:%s)", function, policy.Resource, policy.Action))
	}
	return nil
}

// call runs function for the caller in ctx after check passes.
//
// The SDK runs tool calls on goroutines of its own, outside the HTTP server's
// recovery: a panic in a function would end the process for every tenant. It
// is caught here and reported as the function failing.
func (a ERPAccess) call(ctx context.Context, function string, payload map[string]any) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logging.InfraEvent(ctx, slog.LevelError, "ai.erp_function.panicked",
				slog.String("function", function),
				slog.String("panic", fmt.Sprint(recovered)),
				slog.String("stack", string(debug.Stack())),
			)
			result, err = nil, apperr.Internal("the lookup failed", nil)
		}
	}()
	if err := a.check(ctx, function); err != nil {
		return nil, err
	}
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, apperr.BadRequest(fmt.Sprintf("payload of %s is not valid JSON: %v", function, err))
	}
	result, err = a.registry().Dispatch(ctx, function, raw)
	if err != nil {
		return nil, err
	}
	if indicator, ok := result.(functions.SuccessIndicator); ok && !indicator.IsSuccess() {
		return nil, apperr.BadRequest(function + " did not succeed")
	}
	return result, nil
}
