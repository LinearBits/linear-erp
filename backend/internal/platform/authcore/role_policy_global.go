package authcore

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var (
	globalPolicyLoaderMu sync.RWMutex
	globalPolicyLoader   *RolePolicyLoader
)

// SetRolePolicyLoader sets the package-level role policy loader.
func SetRolePolicyLoader(loader *RolePolicyLoader) {
	globalPolicyLoaderMu.Lock()
	globalPolicyLoader = loader
	globalPolicyLoaderMu.Unlock()
}

func getRolePolicyLoader() *RolePolicyLoader {
	globalPolicyLoaderMu.RLock()
	defer globalPolicyLoaderMu.RUnlock()
	return globalPolicyLoader
}

// GetRolePolicyLoaderForInvalidation returns the global loader for cache invalidation.
func GetRolePolicyLoaderForInvalidation() *RolePolicyLoader {
	return getRolePolicyLoader()
}

// LoadRolePolicyForScope loads ABAC policy for the active tenant scope.
func LoadRolePolicyForScope(ctx context.Context, roleID, roleType, tenantID string) *RolePolicy {
	loader := getRolePolicyLoader()
	if loader == nil {
		return nil
	}
	policy, err := loader.LoadRolePolicy(ctx, roleID, roleType, tenantID)
	if err != nil {
		logging.LogInfraWarning(ctx, "auth.role_policy.load_for_scope_failed", "auth.LoadRolePolicyForScope", "load_role_policy", err)
		return nil
	}
	if policy == nil {
		return nil
	}
	return policy
}
