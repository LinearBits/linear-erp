package app

import (
	"context"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
)

// clusterGoodbye is how long stopping waits to tell the other servers.
const clusterGoodbye = 2 * time.Second

func startRuntimeHub(infra *Infra, pluginEnabled pluginkit.EnablementReader, security *erpsecurity.Store) (wsHub *adaptershttp.WSHub, cancel context.CancelFunc) {
	bus := infra.Cluster
	wsHub = adaptershttp.NewWSHub()
	wsHub.ConnectCluster(bus)

	// Wire WS permission broadcast and revocation disconnect hooks so RBAC,
	// tenant suspension/deletion, and account detachment apply immediately.
	platformauth.SetWSPermissionBroadcast(wsHub.BroadcastPermissionChanged)
	platformauth.SetWSDisconnectTenant(func(tenantID string) { wsHub.DisconnectTenant(tenantID) })
	platformauth.SetWSDisconnectUser(func(userID string) { wsHub.DisconnectUser(userID) })

	platformhttp.ShareInvalidations(bus)
	platformhttp.ShareTenantSecurity(bus, security)
	platformhttp.ShareWSTickets(infra.RDB, infra.DB)
	shareEnablement(bus, pluginEnabled)
	hits := cluster.ShareHits(bus)
	setupEventSubscriptions(infra.EventBus, wsHub, infra.Cache)

	wsHubCtx, wsHubCancel := context.WithCancel(logging.RootContext("server", "ws_hub"))
	go superviseLoop(wsHubCtx, "ws_hub", wsHub.Run)
	if bus == nil {
		return wsHub, wsHubCancel
	}
	left := make(chan struct{})
	safe.GoFunc("erp.cluster", func() {
		defer close(left)
		superviseLoop(wsHubCtx, "cluster", bus.Run)
	})
	go superviseLoop(wsHubCtx, "cluster_hits", hits.Run)
	go superviseLoop(wsHubCtx, "ws_presence", wsHub.KeepPresence)
	return wsHub, func() {
		wsHubCancel()
		select {
		case <-left:
		case <-time.After(clusterGoodbye):
		}
	}
}

// enablementPublisher tells the other servers that a workspace switched an app
// on or off.
type enablementPublisher struct{ bus *cluster.Bus }

func (p enablementPublisher) Publish(ctx context.Context, channel, tenantID string) error {
	return p.bus.Publish(ctx, channel, tenantID)
}

func shareEnablement(bus *cluster.Bus, enabled pluginkit.EnablementReader) {
	cache, ok := enabled.(*pluginkit.CachingEnablementReader)
	if !ok || cache == nil {
		return
	}
	bus.HandleText(pluginkit.EnablementInvalidatePubSubChannel, func(tenantID string) {
		cache.Invalidate(tenantID)
	})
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
