package http

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	tenantCacheInvalidationChannel = "tenant:cache:invalidate"
	tenantCachePublishTimeout      = 2 * time.Second
)

// tenantCachePublisher carries InvalidateTenantCache to the other replicas;
// nil (no Redis) keeps it local.
var tenantCachePublisher atomic.Pointer[redis.Client]

// StartTenantCacheInvalidationSubscriber evicts tenant IDs published on the
// Redis invalidation channel from the local in-process caches until ctx is
// cancelled (e.g. application shutdown), and makes InvalidateTenantCache
// publish on the channel. No-op when rdb is nil.
func StartTenantCacheInvalidationSubscriber(ctx context.Context, rdb *redis.Client) {
	if rdb == nil {
		return
	}
	tenantCachePublisher.Store(rdb)
	StartRedisSubscriber(ctx, rdb, "tenant_cache", tenantCacheInvalidationChannel, func(tenantID string) {
		if tenantID == "" {
			return
		}
		forgetTenantLocally(tenantID)
		logging.InfraEvent(
			ctx, slog.LevelDebug, "tenant_cache.invalidated_via_pubsub",
			slog.String("tenant_id", tenantID),
		)
	})
}

// InvalidateTenantCache drops a tenant's cached lookup, the hosts resolved to
// it and its user-status decisions on every replica so the next request
// re-queries the database. Call when a tenant is deleted, suspended,
// reactivated or renamed, or its host changes.
func InvalidateTenantCache(tenantID string) {
	forgetTenantLocally(tenantID)
	rdb := tenantCachePublisher.Load()
	if rdb == nil || tenantID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(logging.RootContext("tenant_cache", "publish"), tenantCachePublishTimeout)
	defer cancel()
	if err := rdb.Publish(ctx, tenantCacheInvalidationChannel, tenantID).Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "tenant_cache.publish_invalidation_failed",
			slog.String("tenant_id", tenantID),
			logging.ErrorAttr(err),
		)
	}
}

func forgetTenantLocally(tenantID string) {
	tenantLookupResults.delete(tenantID)
	forgetTenantSubscription(tenantID)
	forgetTenantHosts(tenantID)
	platformauth.ForgetTenantUserStatus(tenantID)
	platformauth.DisconnectTenantWS(tenantID)
}

func forgetTenantHosts(tenantID string) {
	tenantID = tenant.SanitizeID(tenantID)
	if tenantID == "" {
		return
	}
	hostTenantCache.RemoveWhereValue(func(t map[string]any) bool {
		id, _ := t["id"].(string)
		return strings.EqualFold(tenant.SanitizeID(id), tenantID)
	})
}
