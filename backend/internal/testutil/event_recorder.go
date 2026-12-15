package testutil

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// EventRecorder wraps [events.Bus] and records every published event via a "*" subscriber.
type EventRecorder struct {
	Bus *events.Bus

	mu       sync.Mutex
	captured []events.Event
}

// NewEventRecorder returns a bus plus recorder; a "*" subscriber captures all publishes.
func NewEventRecorder() *EventRecorder {
	b := events.NewBus()
	r := &EventRecorder{Bus: b}
	b.Subscribe("*", "testutil.recorder", func(_ context.Context, e events.Event) error {
		r.mu.Lock()
		r.captured = append(r.captured, e)
		r.mu.Unlock()
		return nil
	})
	return r
}

// Events returns a copy of captured events.
func (r *EventRecorder) Events() []events.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]events.Event, len(r.captured))
	copy(out, r.captured)
	return out
}

// Reset clears captured events (for subtests).
func (r *EventRecorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.captured = r.captured[:0]
}
