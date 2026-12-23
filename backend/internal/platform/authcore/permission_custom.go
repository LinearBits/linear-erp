package authcore

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// globalCustomRoleLoader holds the package-level CustomRoleLoader instance.
var (
	globalLoaderMu sync.RWMutex
	globalLoader   *CustomRoleLoader
)

// rbacInvalidatePublish broadcasts cache busts to peer instances (Redis pub/sub).
var rbacInvalidatePublish func(context.Context, string)

// wsPermissionBroadcast pushes a permission_changed WebSocket message to all
// connected clients of a tenant. Set during app bootstrap via
// SetWSPermissionBroadcast so the auth package does not import the WS adapter.
var wsPermissionBroadcast func(tenantID string)

var (
	wsDisconnectMu     sync.RWMutex
	wsDisconnectTenant func(tenantID string)
	wsDisconnectUser   func(userID string)
)

type rbacInvalidationListener struct {
	id uint64
	fn func(ctx context.Context, roleID string)
}

var (
	rbacListenersMu  sync.RWMutex
	rbacNextListener uint64
	rbacListeners    []rbacInvalidationListener
)

// AddRBACInvalidationListener subscribes an in-process callback (for example,
// embedded host session caches) to RBAC/role/permission invalidations and
// returns a function that removes the subscription.
func AddRBACInvalidationListener(fn func(ctx context.Context, roleID string)) func() {
	if fn == nil {
		return func() {}
	}
	rbacListenersMu.Lock()
	rbacNextListener++
	id := rbacNextListener
	rbacListeners = append(rbacListeners, rbacInvalidationListener{id: id, fn: fn})
	rbacListenersMu.Unlock()
	return func() {
		rbacListenersMu.Lock()
		defer rbacListenersMu.Unlock()
		for i, listener := range rbacListeners {
			if listener.id == id {
				rbacListeners = append(rbacListeners[:i], rbacListeners[i+1:]...)
				break
			}
		}
	}
}

// SetCustomRoleLoader sets the package-level custom role loader.
func SetCustomRoleLoader(loader *CustomRoleLoader) {
	globalLoaderMu.Lock()
	globalLoader = loader
	globalLoaderMu.Unlock()
}

// SetRBACInvalidationPublisher registers cross-instance custom-role cache invalidation.
func SetRBACInvalidationPublisher(fn func(context.Context, string)) {
	rbacInvalidatePublish = fn
}

// SetWSPermissionBroadcast registers the WebSocket broadcast function called
// after any RBAC mutation so connected browser tabs receive permission_changed.
func SetWSPermissionBroadcast(fn func(tenantID string)) {
	wsPermissionBroadcast = fn
}

// SetWSDisconnectTenant registers the callback that drops active WebSocket
// clients for a suspended or deleted tenant without importing the WS adapter.
func SetWSDisconnectTenant(fn func(tenantID string)) {
	wsDisconnectMu.Lock()
	wsDisconnectTenant = fn
	wsDisconnectMu.Unlock()
}

// DisconnectTenantWS invokes the registered tenant WebSocket disconnect hook.
func DisconnectTenantWS(tenantID string) {
	if tenantID == "" {
		return
	}
	wsDisconnectMu.RLock()
	fn := wsDisconnectTenant
	wsDisconnectMu.RUnlock()
	if fn != nil {
		fn(tenantID)
	}
}

// SetWSDisconnectUser registers the callback that drops active WebSocket
// clients for a deactivated or detached user without importing the WS adapter.
func SetWSDisconnectUser(fn func(userID string)) {
	wsDisconnectMu.Lock()
	wsDisconnectUser = fn
	wsDisconnectMu.Unlock()
}

// DisconnectUserWS invokes the registered user WebSocket disconnect hook.
func DisconnectUserWS(userID string) {
	if userID == "" {
		return
	}
	wsDisconnectMu.RLock()
	fn := wsDisconnectUser
	wsDisconnectMu.RUnlock()
	if fn != nil {
		fn(userID)
	}
}

// ApplyRBACInvalidation makes this process read a changed role, or every role
// without a roleID, again.
func ApplyRBACInvalidation(ctx context.Context, roleID string) {
	forgetRoleLocally(roleID)
	tellRBACListeners(ctx, roleID)
}

func forgetRoleLocally(roleID string) {
	if loader := getCustomRoleLoader(); loader != nil {
		if roleID == "" {
			loader.InvalidateAll()
		} else {
			loader.InvalidateCache(roleID)
		}
	}
	if policyLoader := getRolePolicyLoader(); policyLoader != nil {
		if roleID == "" {
			policyLoader.InvalidateAll()
		} else {
			policyLoader.InvalidateCache(roleID)
		}
	}
	BumpPolicyRevision()
}

func tellRBACListeners(ctx context.Context, roleID string) {
	rbacListenersMu.RLock()
	listeners := append([]rbacInvalidationListener(nil), rbacListeners...)
	rbacListenersMu.RUnlock()
	for _, listener := range listeners {
		listener.fn(ctx, roleID)
	}
}

// PublishCustomRoleInvalidation clears local cache and notifies peer instances.
func PublishCustomRoleInvalidation(ctx context.Context, roleID string) {
	forgetRoleLocally(roleID)
	if rbacInvalidatePublish != nil {
		rbacInvalidatePublish(ctx, roleID)
	}
	// Notify connected browser clients so they can invalidate their
	// in-memory permission caches without waiting for the next poll.
	if wsPermissionBroadcast != nil {
		tenantID := tenant.FromContext(ctx).TenantID
		if tenantID != "" {
			wsPermissionBroadcast(tenantID)
		}
	}
	tellRBACListeners(ctx, roleID)
}

// PublishRBACPolicyInvalidation busts permission/policy caches after any RBAC mutation.
func PublishRBACPolicyInvalidation(ctx context.Context, roleID string) {
	PublishCustomRoleInvalidation(ctx, roleID)
}

func getCustomRoleLoader() *CustomRoleLoader {
	globalLoaderMu.RLock()
	defer globalLoaderMu.RUnlock()
	return globalLoader
}

// GetCustomRoleLoaderForInvalidation returns the global loader for cache invalidation.
func GetCustomRoleLoaderForInvalidation() *CustomRoleLoader {
	return getCustomRoleLoader()
}
