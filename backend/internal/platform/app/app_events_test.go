package app

import (
	"context"
	"testing"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestSetupEventSubscriptions_invokesSubscribers(t *testing.T) {
	bus := events.NewBus()
	var got events.Event
	bus.Subscribe(events.SaleCreated, "test", func(_ context.Context, e events.Event) error {
		got = e
		return nil
	})
	setupEventSubscriptions(bus, adaptershttp.NewWSHub(), nil)
	ctx := context.Background()
	bus.Publish(ctx, events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-a",
		CompanyID: "company-a",
		EntityID:  "sale-1",
		Payload:   map[string]any{"entity_type": "Sale"},
	})
	if got.Type != events.SaleCreated {
		t.Fatalf("event type = %q, want %q", got.Type, events.SaleCreated)
	}
	if got.TenantID != "tenant-a" || got.CompanyID != "company-a" || got.EntityID != "sale-1" {
		t.Fatalf("unexpected event payload: %+v", got)
	}
}

func TestSetupEventSubscriptions_unroutableHandler(t *testing.T) {
	bus := events.NewBus()
	var called bool
	bus.SetUnroutableHandler(func(_ context.Context, e events.Event) error {
		called = true
		if e.TenantID != "tenant-x" {
			t.Fatalf("tenant_id = %q", e.TenantID)
		}
		return nil
	})
	bus.Publish(context.Background(), events.Event{
		Type:     events.Type("custom.unroutable.test"),
		TenantID: "tenant-x",
		EntityID: "e-1",
	})
	if !called {
		t.Fatal("expected unroutable handler to run when no subscribers are registered")
	}

	// Full setup registers wildcard handlers, so unroutable is not invoked for normal events.
	wired := events.NewBus()
	setupEventSubscriptions(wired, adaptershttp.NewWSHub(), nil)
	wired.Publish(context.Background(), events.Event{
		Type:     events.Type("custom.unroutable.test"),
		TenantID: "tenant-y",
	})
}
