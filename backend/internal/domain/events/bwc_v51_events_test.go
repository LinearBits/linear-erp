package events

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestBWC415_EventsCleanShutdown_DrainsInFlight(t *testing.T) {
	bus := NewBus()
	bus.handlerSem = make(chan struct{}, 1)

	gate := make(chan struct{})
	var finished atomic.Int32
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error {
		<-gate
		finished.Add(1)
		return nil
	})

	done := make(chan struct{})
	go func() {
		bus.Publish(context.Background(), Event{Type: SaleCreated, EntityID: "s1"})
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("publish returned before in-flight handler finished")
	case <-time.After(50 * time.Millisecond):
	}

	close(gate)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("publish did not complete after handler drain")
	}
	if finished.Load() != 1 {
		t.Fatalf("finished=%d want 1", finished.Load())
	}
}
