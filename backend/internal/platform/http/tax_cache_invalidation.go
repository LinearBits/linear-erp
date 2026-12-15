package http

import (
	"context"
	"log/slog"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// StartTaxCacheInvalidationSubscriber listens on the Redis pub/sub channel used
// by the tax repository and calls InvalidateTaxCache on this replica whenever
// another instance writes a zone or rule change.
//
// This closes the multi-replica staleness gap introduced by the in-process
// sync.Map cache (B3-24): without this subscriber, a write on replica A evicts
// only A's cache; replicas B and C continue serving stale data until TTL expiry.
//
// Runs until ctx is cancelled; see [StartRedisSubscriber]. No-op when rdb is nil.
func StartTaxCacheInvalidationSubscriber(ctx context.Context, rdb *redis.Client) {
	StartRedisSubscriber(ctx, rdb, "tax_cache", plugincaps.TaxCacheInvalidationChannel, func(tenantID string) {
		if tenantID == "" {
			return
		}
		plugincaps.InvalidateGlobalTaxCache(tenantID)
		logging.InfraEvent(ctx, slog.LevelDebug, "tax_cache.invalidated_via_pubsub",
			slog.String("tenant_id", tenantID),
		)
	})
}
