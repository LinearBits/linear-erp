package events

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

type singleOutbox struct{ events []Event }

func (o *singleOutbox) Enqueue(_ context.Context, event Event) error {
	o.events = append(o.events, event)
	return nil
}

type batchOutbox struct {
	singleOutbox
	batches int
	err     error
}

func (o *batchOutbox) EnqueueBatch(_ context.Context, batch []Event) error {
	o.batches++
	o.events = append(o.events, batch...)
	return o.err
}

func aboutProducts(n int) []EntityPayload {
	about := make([]EntityPayload, n)
	for i := range about {
		about[i] = EntityPayload{EntityID: fmt.Sprintf("p%d", i), Payload: map[string]any{"n": i}}
	}
	return about
}

// Events are delivered in the order of their timestamps, which the outbox
// stores to the microsecond: a batch keeps its order there.
func TestPublishDomainEventsKeepsTheOrderOfABatch(t *testing.T) {
	outbox := &batchOutbox{}
	if err := PublishDomainEvents(context.Background(), nil, outbox, StockUpdated, "t1", "c1", "Product", aboutProducts(200)); err != nil {
		t.Fatal(err)
	}
	if outbox.batches != 1 || len(outbox.events) != 200 {
		t.Fatalf("batches = %d, events = %d", outbox.batches, len(outbox.events))
	}
	var last time.Time
	for i, event := range outbox.events {
		if event.EntityID != fmt.Sprintf("p%d", i) || event.Payload["entity_type"] != "Product" || event.Type != StockUpdated ||
			event.TenantID != "t1" || event.CompanyID != "c1" || event.SchemaVersion == "" {
			t.Fatalf("event %d = %+v", i, event)
		}
		if at := event.Timestamp.Truncate(time.Microsecond); !at.After(last) {
			t.Fatalf("event %d is stamped %s, not after %s", i, at, last)
		} else {
			last = at
		}
	}
}

func TestPublishDomainEventsReportsAFailedBatch(t *testing.T) {
	outbox := &batchOutbox{err: errors.New("outbox down")}
	if err := PublishDomainEvents(context.Background(), nil, outbox, StockUpdated, "t1", "c1", "Product", aboutProducts(2)); !errors.Is(err, outbox.err) {
		t.Fatalf("err = %v", err)
	}
}

func TestPublishDomainEventsWithoutABatchOutbox(t *testing.T) {
	outbox := &singleOutbox{}
	if err := PublishDomainEvents(context.Background(), nil, outbox, StockUpdated, "t1", "c1", "Product", aboutProducts(3)); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 3 || outbox.events[2].EntityID != "p2" {
		t.Fatalf("events = %+v", outbox.events)
	}
}
