package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// PermissionEngine is the single RBAC/ABAC policy contract that authorization
// ports depend on. It exists so modules (starting with the auth module's own
// AuthorizationPort adapter) hold an injected policy engine instead of calling
// platform/authcore package-level functions directly — the last hop in making
// AuthorizationPort the only authorization path, with zero global state
// baked into the call chain.
//
// The concrete implementation lives in platform/authcore (the single RBAC/ABAC
// engine); the composition root injects it once at module construction time.
type PermissionEngine interface {
	// CheckPermission returns nil when the caller (resolved from ctx) holds the
	// given resource/action permission, or an error otherwise.
	CheckPermission(ctx context.Context, resource, action string) error
	// CheckPermissionWithLimits performs the same check as CheckPermission and
	// additionally returns the caller's role-scoped operational limits.
	CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error)
	// ListEffectivePermissions returns the resource->action->granted map for the
	// given role (falling back to context-resolved role when role is empty).
	ListEffectivePermissions(ctx context.Context, role, roleID, baseRoleType string) map[string]map[string]bool
	// NormalizeAction canonicalizes a free-form action string (e.g. "View" ->
	// "view") the same way the RBAC engine does internally, so callers building
	// AuthorizeRequest/CheckPermission arguments stay consistent with it.
	NormalizeAction(action string) string
}
