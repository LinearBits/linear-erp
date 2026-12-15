package http

import (
	"context"
	"log/slog"

	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const rbacCacheInvalidationChannel = "rbac:custom_role:invalidate"

// PublishRBACCacheInvalidation notifies all instances to evict a custom role's
// permission cache (or all roles when roleID is empty).
func PublishRBACCacheInvalidation(ctx context.Context, rdb *redis.Client, roleID string) {
	if rdb == nil {
		return
	}
	payload := roleID
	if payload == "" {
		payload = "*"
	}
	if err := rdb.Publish(ctx, rbacCacheInvalidationChannel, payload).Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "rbac_cache.publish_invalidation_failed",
			slog.String("role_id", roleID),
			logging.ErrorAttr(err),
		)
	}
}

// StartRBACCacheInvalidationSubscriber evicts custom-role permission caches
// published by other instances until ctx is cancelled. No-op when rdb is nil.
func StartRBACCacheInvalidationSubscriber(ctx context.Context, rdb *redis.Client) {
	StartRedisSubscriber(ctx, rdb, "rbac_cache", rbacCacheInvalidationChannel, func(roleID string) {
		loader := platformauth.GetCustomRoleLoaderForInvalidation()
		if loader == nil {
			return
		}
		all := roleID == "*" || roleID == ""
		if all {
			loader.InvalidateAll()
		} else {
			loader.InvalidateCache(roleID)
		}
		if policyLoader := platformauth.GetRolePolicyLoaderForInvalidation(); policyLoader != nil {
			if all {
				policyLoader.InvalidateAll()
			} else {
				policyLoader.InvalidateCache(roleID)
			}
		}
		platformauth.BumpPolicyRevision()
		// Role assignments publish "*": a removed membership must stop
		// granting company access right away, not after the cache TTL.
		if all {
			clearCompanyAccessCache()
		}
	})
}
