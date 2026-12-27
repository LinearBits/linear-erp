package app

import (
	"context"
	"log/slog"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// setupEventSubscriptions registers all platform-level event handlers on the event bus:
// observability metrics, WebSocket broadcast, and cache invalidation.
//
// IMPORTANT: This must be called BEFORE the event loop (PollAndDeliver) starts
// and BEFORE any events are published. All subscriptions must be registered during
// bootstrap before events fire, otherwise events can be missed if subscriptions
// are added asynchronously after event delivery begins.
func setupEventSubscriptions(eventBus *events.Bus, wsHub *adaptershttp.WSHub, cacheStore *cache.Store) {
	eventBus.SetUnroutableHandler(func(ctx context.Context, e events.Event) error {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "eventbus.unroutable",
			slog.String("event_type", string(e.Type)),
			slog.String("tenant_id", e.TenantID),
			slog.String("entity_id", e.EntityID),
			slog.String("note", "no subscriber registered for this event type"),
		)
		return nil
	})

	eventBus.Subscribe("*", "platform.metrics", func(_ context.Context, e events.Event) error {
		// RecordDomainEvent is already emitted in events.Bus.Publish; only add fine-grained counters here.
		switch e.Type {
		case events.SaleCreated:
			observability.RecordSale(e.TenantID)
		case events.TransactionVoided:
			observability.RecordReturn(e.TenantID)
		case events.StockUpdated, events.StockAdjusted:
			observability.RecordStockMovement(e.TenantID, string(e.Type))
		case events.PaymentReceived:
			observability.RecordPaymentReceived(e.TenantID)
		case events.SessionOpened:
			observability.RecordPosSessionEvent(e.TenantID, "opened")
		case events.SessionClosed:
			observability.RecordPosSessionEvent(e.TenantID, "closed")
		case events.SaleVoided,
			events.StockLow,
			events.InvoiceCreated,
			events.InvoicePaid,
			events.OrderCreated,
			events.CustomerCreated,
			events.CustomerUpdated,
			events.ProductCreated,
			events.ProductUpdated,
			events.UserCreated,
			events.EntityArchived,
			events.EntityRestored,
			events.EntityDeleted,
			events.PluginRegistered,
			events.PluginEnabled,
			events.PluginDisabled,
			events.PluginDeleted:
			// Optional counters can be added when alerting needs them.
		}
		return nil
	})

	eventBus.Subscribe("*", "platform.websocket", func(_ context.Context, e events.Event) error {
		entityType := ""
		if p, ok := e.Payload["entity_type"].(string); ok {
			entityType = p
		}
		wsHub.BroadcastEntityEvent(e.TenantID, e.CompanyID, entityType, string(e.Type), e.EntityID)
		return nil
	})

	// Invalidate cache on write events via version bump (no SCAN).
	// Register unconditionally: gating on cacheStore.Available() at boot would
	// permanently skip the ONLY invalidation mechanism for the process lifetime if
	// Redis is briefly unreachable at startup, serving stale entity lists forever.
	// InvalidateEntityList already self-guards when the store is unavailable and
	// self-heals once Redis recovers.
	eventBus.Subscribe("*", "platform.entity_list_cache", func(ctx context.Context, e events.Event) error {
		entityType := ""
		if p, ok := e.Payload["entity_type"].(string); ok && p != "" {
			entityType = p
		} else if p, ok := e.Payload["entity_name"].(string); ok && p != "" {
			entityType = p
		}
		if entityType != "" {
			cacheStore.InvalidateEntityList(ctx, e.TenantID, e.CompanyID, entityType)
		}
		return nil
	})
}
