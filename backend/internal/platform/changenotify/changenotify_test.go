package changenotify

import (
	"context"
	"sync"
	"testing"
)

func TestPublishAndSubscribeLocal(t *testing.T) {
	var (
		mu       sync.Mutex
		received []Event
	)
	unsub := Subscribe(func(ev Event) {
		mu.Lock()
		received = append(received, ev)
		mu.Unlock()
	})
	defer unsub()

	Publish(context.Background(), nil, Event{
		Kind:      KindLogic,
		TenantID:  "ten-1",
		CompanyID: "co-1",
		ID:        "sales.credit_check",
	})

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 event, got %d", len(received))
	}
	ev := received[0]
	if ev.Kind != KindLogic || ev.TenantID != "ten-1" || ev.CompanyID != "co-1" || ev.ID != "sales.credit_check" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if ev.Timestamp == 0 || ev.Origin != processOrigin {
		t.Fatalf("expected timestamp and origin to be set: %+v", ev)
	}

	unsub()
	DispatchLocal(Event{Kind: KindWorkflow, TenantID: "ten-1"})
	if len(received) != 1 {
		t.Fatalf("expected no events after unsubscribe, got %d", len(received))
	}
}
