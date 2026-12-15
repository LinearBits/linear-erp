package events

import (
	"context"
	"errors"
	"testing"
)

func TestWithSubscriberPluginGate_SkipsDisabledTenant(t *testing.T) {
	calls := 0
	h := WithSubscriberPluginGate("loyalty", func(_ context.Context, _, pluginID string) (bool, error) {
		return pluginID != "loyalty", nil
	}, func(context.Context, Event) error {
		calls++
		return nil
	})

	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", h)
	bus.Publish(context.Background(), Event{Type: SaleCreated, TenantID: "tenant-a"})

	if calls != 0 {
		t.Fatalf("expected handler to be skipped when plugin disabled, got %d calls", calls)
	}
}

func TestWithSubscriberPluginGate_AllowsEnabledTenant(t *testing.T) {
	calls := 0
	h := WithSubscriberPluginGate("loyalty", func(_ context.Context, _, _ string) (bool, error) {
		return true, nil
	}, func(context.Context, Event) error {
		calls++
		return nil
	})

	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", h)
	bus.Publish(context.Background(), Event{Type: SaleCreated, TenantID: "tenant-a"})

	if calls != 1 {
		t.Fatalf("expected 1 call, got %d", calls)
	}
}

func TestWithSubscriberPluginGate_LookupErrorFailsDelivery(t *testing.T) {
	calls := 0
	h := WithSubscriberPluginGate("loyalty", func(_ context.Context, _, _ string) (bool, error) {
		return false, errors.New("tenant_modules unavailable")
	}, func(context.Context, Event) error {
		calls++
		return nil
	})
	if err := h(context.Background(), Event{Type: SaleCreated, TenantID: "tenant-a"}); err == nil {
		t.Fatal("an unknown enablement must fail the delivery so the outbox retries it")
	}
	if calls != 0 {
		t.Fatalf("handler ran %d times with unknown enablement", calls)
	}
}
