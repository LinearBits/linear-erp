package testutil

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// BusOutbox is an events.OutboxWriter that publishes each enqueued event to
// Bus at once, standing in for the Postgres outbox and its poller. A nil Bus
// discards the events.
type BusOutbox struct{ Bus *events.Bus }

// Enqueue publishes event to the bus.
func (o BusOutbox) Enqueue(ctx context.Context, event events.Event) error {
	if o.Bus != nil {
		o.Bus.Publish(ctx, event)
	}
	return nil
}
