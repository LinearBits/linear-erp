package events

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestEventEnvelopeVersioning_DefaultsVersionAndSchema(t *testing.T) {
	evt := Event{Type: SaleCreated, TenantID: "t1"}
	evt.NormalizeEnvelope()
	if evt.Version != DefaultEventVersion {
		t.Fatalf("version=%d want %d", evt.Version, DefaultEventVersion)
	}
	if evt.SchemaVersion != DefaultSchemaVersion {
		t.Fatalf("schema_version=%q want %q", evt.SchemaVersion, DefaultSchemaVersion)
	}
}

func TestEventsPanicIsolation_ContinuesAfterHandlerPanic(t *testing.T) {
	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { panic("boom") })
	var ok int
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { ok++; return nil })
	bus.Publish(context.Background(), Event{Type: SaleCreated})
	if ok != 1 {
		t.Fatalf("second handler not invoked after panic, ok=%d", ok)
	}
}

func TestEventsBackpressure_BoundedSubscriberPool(t *testing.T) {
	bus := NewBus()
	bus.handlerSem = make(chan struct{}, 1)
	gate := make(chan struct{})
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { <-gate; return nil })
	done := make(chan struct{})
	go func() {
		bus.Publish(context.Background(), Event{Type: SaleCreated})
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("publish should block when subscriber pool saturated")
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)
	<-done
}

func TestBusPublishSubscribe(t *testing.T) {
	bus := NewBus()
	var called atomic.Int32

	bus.Subscribe(SaleCreated, "test", func(_ context.Context, e Event) error {
		called.Add(1)
		if e.EntityID != "sale-1" {
			t.Errorf("expected EntityID sale-1, got %s", e.EntityID)
		}
		return nil
	})

	bus.Publish(context.Background(), Event{
		Type:     SaleCreated,
		EntityID: "sale-1",
	})

	if called.Load() != 1 {
		t.Errorf("expected handler called once, got %d", called.Load())
	}
}

func TestBusWildcardSubscriber(t *testing.T) {
	bus := NewBus()
	var count atomic.Int32

	bus.Subscribe("*", "test", func(_ context.Context, _ Event) error {
		count.Add(1)
		return nil
	})

	bus.Publish(context.Background(), Event{Type: SaleCreated})
	bus.Publish(context.Background(), Event{Type: StockUpdated})
	bus.Publish(context.Background(), Event{Type: PaymentReceived})

	if count.Load() != 3 {
		t.Errorf("expected wildcard handler called 3 times, got %d", count.Load())
	}
}

func TestBusHandlerPanicRecovery(t *testing.T) {
	bus := NewBus()

	bus.Subscribe(SaleCreated, "test", func(_ context.Context, _ Event) error {
		panic("handler blew up")
	})

	bus.Publish(context.Background(), Event{Type: SaleCreated})
}

func TestBusHandlerPanic_LogsEveryOccurrence(t *testing.T) {
	logging.ConfigureErrorLogBurstEvery(10)
	t.Cleanup(func() { logging.ConfigureErrorLogBurstEvery(1) })

	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", func(_ context.Context, _ Event) error {
		panic("handler blew up")
	})

	const n = 5
	for i := 0; i < n; i++ {
		bus.Publish(context.Background(), Event{Type: SaleCreated})
	}
	lines := strings.Count(strings.TrimSpace(buf.String()), "\n")
	if lines < n {
		t.Fatalf("expected at least %d log lines, got %d: %s", n, lines, buf.String())
	}
	var panicLines int
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["msg"] == "eventbus.handler.panic" {
			panicLines++
		}
	}
	if panicLines != n {
		t.Fatalf("expected %d eventbus.handler.panic logs, got %d: %s", n, panicLines, buf.String())
	}
}

func TestBusTimestampAutoSet(t *testing.T) {
	bus := NewBus()
	var received Event

	bus.Subscribe(ProductCreated, "test", func(_ context.Context, e Event) error {
		received = e
		return nil
	})

	bus.Publish(context.Background(), Event{Type: ProductCreated})

	if received.Timestamp.IsZero() {
		t.Error("expected timestamp to be auto-set")
	}
}

func TestBusNoSubscribers(t *testing.T) {
	bus := NewBus()
	bus.Publish(context.Background(), Event{Type: SaleCreated})
}

func TestBusPublish_ManyHandlers(t *testing.T) {
	bus := NewBus()
	var count atomic.Int32
	for range 11 {
		bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { count.Add(1); return nil })
	}
	bus.Publish(context.Background(), Event{Type: SaleCreated})
	if count.Load() != 11 {
		t.Errorf("expected 11 handlers invoked, got %d", count.Load())
	}
}

// TestZeroValueBusSubscribe verifies the zero-value Bus does not panic on
// Subscribe (handlers map is lazily initialized) and dispatches correctly.
func TestZeroValueBusSubscribe(t *testing.T) {
	var bus Bus
	var called atomic.Int32
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { called.Add(1); return nil })
	bus.Publish(context.Background(), Event{Type: SaleCreated})
	if called.Load() != 1 {
		t.Errorf("expected handler called once on zero-value bus, got %d", called.Load())
	}
}

func TestBusHandlerConcurrencyLimitsParallelHandlers(t *testing.T) {
	bus := NewBus()
	bus.handlerSem = make(chan struct{}, 1)

	gate := make(chan struct{})
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error {
		<-gate
		return nil
	})

	blocking := make(chan struct{})
	go func() {
		close(blocking)
		bus.Publish(context.Background(), Event{Type: SaleCreated})
	}()
	<-blocking
	time.Sleep(20 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		bus.Publish(context.Background(), Event{Type: SaleCreated})
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("second publish should block until a handler slot is available")
	case <-time.After(100 * time.Millisecond):
	}
	close(gate)
	<-done
}

// Publish must report failure when a handler exceeds the advisory
// timeout: the outbox dispatcher uses this outcome to decide delivered-vs-retry,
// so a timed-out (possibly aborted) handler reported as OK would ack — and lose
// — the event. Guards the named-return fix in invokeHandler.
func TestPublishOutcome_TimedOutHandlerReportsFailure(t *testing.T) {
	bus := NewBus()
	bus.handlerTimeout = 10 * time.Millisecond
	bus.Subscribe(SaleCreated, "test", func(ctx context.Context, _ Event) error {
		<-ctx.Done() // ctx-aware handler aborts at the deadline with work undone
		return nil
	})
	if publishOK(bus, Event{Type: SaleCreated}) {
		t.Fatal("expected outcome=false for a handler that hit the advisory timeout")
	}
}

func TestPublishOutcome_PanickedHandlerReportsFailure(t *testing.T) {
	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { panic("boom") })
	if publishOK(bus, Event{Type: SaleCreated}) {
		t.Fatal("expected outcome=false for a panicking handler")
	}
}

func TestPublishOutcome_HealthyHandlerReportsSuccess(t *testing.T) {
	bus := NewBus()
	bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { return nil })
	if !publishOK(bus, Event{Type: SaleCreated}) {
		t.Fatal("expected outcome=true for a fast, healthy handler")
	}
}

// Two subscribers built from the same method share a function pointer, so
// identity-based removal could unsubscribe the wrong one. The handle must
// remove exactly the registration it was returned for.
type recordingListener struct {
	calls atomic.Int32
}

func (l *recordingListener) handle(context.Context, Event) error { l.calls.Add(1); return nil }

func TestSubscription_UnsubscribeRemovesExactlyThatRegistration(t *testing.T) {
	bus := NewBus()
	a, b := &recordingListener{}, &recordingListener{}
	subA := bus.Subscribe(SaleCreated, "test", a.handle)
	bus.Subscribe(SaleCreated, "test", b.handle)

	subA.Unsubscribe()
	bus.Publish(context.Background(), Event{Type: SaleCreated})

	if got := a.calls.Load(); got != 0 {
		t.Fatalf("unsubscribed listener A still called %d time(s)", got)
	}
	if got := b.calls.Load(); got != 1 {
		t.Fatalf("listener B should survive A's unsubscribe, called %d time(s)", got)
	}
}

func TestSubscriptionUnsubscribe_NilAndDoubleCallSafe(t *testing.T) {
	var nilSub *Subscription
	nilSub.Unsubscribe() // must not panic

	bus := NewBus()
	sub := bus.Subscribe(SaleCreated, "test", func(context.Context, Event) error { return nil })
	sub.Unsubscribe()
	sub.Unsubscribe() // idempotent
}

func publishOK(bus *Bus, event Event) bool {
	ok, _ := bus.PublishSkipping(context.Background(), event, nil)
	return ok
}

// A workflow run's writes must mark the events they cause whichever module
// publishes them, so the workflow event listener can stop trigger loops.
func TestPublishDomainEvent_StampsWorkflowOrigin(t *testing.T) {
	bus := NewBus()
	var got Event
	bus.Subscribe(StockUpdated, "test.origin", func(_ context.Context, e Event) error {
		got = e
		return nil
	})
	ctx := WithWorkflowOrigin(context.Background(), WorkflowOrigin{WorkflowID: "wf-1", Depth: 1})

	if err := PublishDomainEvent(ctx, bus, nil, StockUpdated, "tenant-1", "company-1", "product-1", "Product", map[string]any{"qty": 1}); err != nil {
		t.Fatalf("PublishDomainEvent: %v", err)
	}
	origin, ok := WorkflowOriginFromPayload(got.Payload)
	if !ok || origin.WorkflowID != "wf-1" || origin.Depth != 1 {
		t.Fatalf("origin = %+v (present=%v), want workflow wf-1 at depth 1", origin, ok)
	}
}
