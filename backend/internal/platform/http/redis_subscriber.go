package http

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const subscriberReconnectBackoff = 3 * time.Second

// StartRedisSubscriber runs onMsg for every payload published on channel until
// ctx is cancelled. The subscription reconnects after subscriberReconnectBackoff
// when it drops (Redis restart, network blip), and a panic in onMsg is logged
// and followed by a reconnect instead of silently ending cross-instance
// invalidation for the rest of the process. No-op when rdb is nil. Log events
// are prefixed with name (e.g. "tenant_cache.subscriber_connected").
func StartRedisSubscriber(ctx context.Context, rdb *redis.Client, name, channel string, onMsg func(payload string)) {
	if rdb == nil {
		return
	}
	safe.Go(ctx, "erp.redis_subscriber."+name, func(ctx context.Context) {
		for {
			runRedisSubscription(ctx, rdb, name, channel, onMsg)
			if ctx.Err() != nil {
				return
			}
			logging.InfraEvent(
				ctx, slog.LevelWarn, name+".subscriber_reconnecting",
				slog.Duration("backoff", subscriberReconnectBackoff),
			)
			if err := safe.SleepContext(ctx, subscriberReconnectBackoff); err != nil {
				return
			}
		}
	})
}

// runRedisSubscription subscribes and dispatches messages until the
// subscription channel closes, ctx is cancelled or onMsg panics.
func runRedisSubscription(ctx context.Context, rdb *redis.Client, name, channel string, onMsg func(string)) {
	defer func() {
		if p := recover(); p != nil {
			logging.LogPanic(ctx, name+".subscriber_panic", p)
		}
	}()
	sub := rdb.Subscribe(ctx, channel)
	defer func() {
		if err := sub.Close(); err != nil && ctx.Err() == nil {
			logging.InfraEvent(ctx, slog.LevelDebug, name+".subscriber_close_error", logging.ErrorAttr(err))
		}
	}()

	// Verify the subscription was established (catches immediate Redis errors).
	if _, err := sub.Receive(ctx); err != nil {
		if ctx.Err() == nil {
			logging.InfraEvent(ctx, slog.LevelWarn, name+".subscriber_connect_failed", logging.ErrorAttr(err))
		}
		return
	}
	logging.InfraEvent(ctx, slog.LevelInfo, name+".subscriber_connected")

	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			onMsg(msg.Payload)
		}
	}
}
