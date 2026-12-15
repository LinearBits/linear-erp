package app

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-bits/shared/safe"
)

func startRuntimeHub(
	rdb *redis.Client,
	eventBus *events.Bus,
	cacheStore *cache.Store,
	pluginEnabled pluginkit.EnablementReader,
) (wsHub *adaptershttp.WSHub, cancel context.CancelFunc) {
	wsHub = adaptershttp.NewWSHub()
	wsHubCtx, wsHubCancel := context.WithCancel(logging.RootContext("server", "ws_hub"))
	go superviseLoop(wsHubCtx, "ws_hub", wsHub.Run)

	// Wire WS permission broadcast and revocation disconnect hooks so RBAC,
	// tenant suspension/deletion, and account detachment apply immediately.
	platformauth.SetWSPermissionBroadcast(wsHub.BroadcastPermissionChanged)
	platformauth.SetWSDisconnectTenant(func(tenantID string) { wsHub.DisconnectTenant(tenantID) })
	platformauth.SetWSDisconnectUser(func(userID string) { wsHub.DisconnectUser(userID) })

	// Cross-instance tenant cache invalidation (GAP-003):
	// subscribe so all instances evict stale tenant cache entries when a tenant
	// is updated or soft-deleted on any instance.
	platformhttp.StartTenantCacheInvalidationSubscriber(wsHubCtx, rdb)
	platformhttp.StartRBACCacheInvalidationSubscriber(wsHubCtx, rdb)
	platformhttp.StartUserSignOutSubscriber(wsHubCtx, rdb)
	platformhttp.StartTaxCacheInvalidationSubscriber(wsHubCtx, rdb)
	startPluginEnablementInvalidationSubscriber(wsHubCtx, rdb, pluginEnabled)
	setupEventSubscriptions(eventBus, wsHub, cacheStore)
	return wsHub, wsHubCancel
}

// superviseLoop runs a process-lifetime loop until ctx is cancelled. A panic
// is logged and the loop restarted after a short pause, so one bad message
// cannot crash the process or leave the loop (and every sender blocked on its
// channels) dead.
func superviseLoop(ctx context.Context, name string, run func(context.Context)) {
	const restartDelay = time.Second
	for ctx.Err() == nil {
		func() {
			defer func() {
				if p := recover(); p != nil {
					logging.LogPanic(ctx, name+".panic", p)
				}
			}()
			run(ctx)
		}()
		_ = safe.SleepContext(ctx, restartDelay)
	}
}
