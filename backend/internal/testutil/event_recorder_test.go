package testutil

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

func TestEventRecorder_CapturesPublished(t *testing.T) {
	r := NewEventRecorder()
	ctx := context.Background()
	r.Bus.Publish(ctx, events.Event{
		Type:      events.ProductCreated,
		TenantID:  "t1",
		CompanyID: "c1",
	})
	got := r.Events()
	if len(got) != 1 || got[0].Type != events.ProductCreated {
		t.Fatalf("got %+v", got)
	}
	r.Reset()
	if len(r.Events()) != 0 {
		t.Fatal("expected reset")
	}
}

func TestEventRecorder_SaleCreatedObservable(t *testing.T) {
	rec := NewEventRecorder()
	var saw bool
	rec.Bus.Subscribe(events.SaleCreated, "test", func(ctx context.Context, e events.Event) error {
		saw = true
		if e.TenantID != "t1" || e.CompanyID != "c1" {
			t.Fatalf("scope: %+v", e)
		}
		return nil
	})
	rec.Bus.Publish(context.Background(), events.Event{
		Type: events.SaleCreated, TenantID: "t1", CompanyID: "c1", EntityID: "sale-1",
	})
	if !saw {
		t.Fatal("subscriber not invoked")
	}
	if len(rec.Events()) == 0 {
		t.Fatal("recorder should capture wildcard events")
	}
}
