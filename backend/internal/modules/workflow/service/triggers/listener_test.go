package triggers

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// stubEventRunner queues runs into a list.
type stubEventRunner struct {
	*fixedTriggers
	mu       sync.Mutex
	queued   []string
	queueErr error
}

func (s *stubEventRunner) QueueERPTrigger(_ context.Context, workflowID string, _ nodes.ERPTriggerData, _ events.WorkflowOrigin, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queueErr != nil {
		return s.queueErr
	}
	s.queued = append(s.queued, workflowID)
	return nil
}

func (s *stubEventRunner) runs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queued)
}

func enabledListener(runner EventTriggerService) *EventListener {
	return NewEventListener(runner, events.NewBus()).
		WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
}

func TestEventListener_UnconfiguredPluginGateFailsDelivery(t *testing.T) {
	bus := events.NewBus()
	runner := &stubEventRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-1")}
	el := NewEventListener(runner, bus)
	el.Start(context.Background())
	defer el.Stop()

	ok, succeeded := bus.PublishSkipping(context.Background(), events.Event{
		Type: events.OrderCreated, TenantID: "tenant-1",
	}, nil)
	if ok || len(succeeded) != 0 || runner.listCalls.Load() != 0 {
		t.Fatalf("unconfigured gate delivered event: ok=%v succeeded=%v listCalls=%d", ok, succeeded, runner.listCalls.Load())
	}
}

func TestEventListener_QueueFailureRetainsDelivery(t *testing.T) {
	bus := events.NewBus()
	runner := &stubEventRunner{fixedTriggers: triggersOn(events.OrderCreated, "workflow-1"), queueErr: errors.New("database unavailable")}
	el := NewEventListener(runner, bus).WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
	el.Start(context.Background())
	defer el.Stop()
	event := events.Event{Type: events.OrderCreated, TenantID: "tenant-1", CompanyID: "company-1"}
	if ok, succeeded := bus.PublishSkipping(context.Background(), event, nil); ok || len(succeeded) != 0 {
		t.Fatalf("failed queue acknowledged delivery: ok=%v succeeded=%v", ok, succeeded)
	}
	runner.mu.Lock()
	runner.queueErr = nil
	runner.mu.Unlock()
	if ok, succeeded := bus.PublishSkipping(context.Background(), event, nil); !ok || len(succeeded) != 1 {
		t.Fatalf("recovered queue did not acknowledge delivery: ok=%v succeeded=%v", ok, succeeded)
	}
}

func TestEventListener_PluginDisabledTenantReadsNothing(t *testing.T) {
	runner := &stubEventRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-1")}
	el := NewEventListener(runner, nil).
		WithPluginEnabled(func(_ context.Context, _, pluginID string) (bool, error) { return pluginID != "workflow", nil })
	if err := el.handleEvent(context.Background(), events.Event{Type: events.OrderCreated, TenantID: "tenant-disabled"}); err != nil {
		t.Fatal(err)
	}
	if runner.listCalls.Load() != 0 || runner.versionCalls.Load() != 0 || len(runner.runs()) != 0 {
		t.Fatalf("a tenant without the workflow plugin read triggers or queued runs")
	}
}

// The index is read once, then trusted for versionCheckInterval; after that a
// version check that finds no change keeps it, and a change (a save on
// another server) reloads it.
func TestEventListener_TriggerIndexFollowsTheWorkflowsVersion(t *testing.T) {
	runner := &stubEventRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-old")}
	el := enabledListener(runner)
	event := events.Event{Type: events.OrderCreated, TenantID: "t1", CompanyID: "c1"}
	for range 3 {
		if err := el.handleEvent(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	if runner.listCalls.Load() != 1 || runner.versionCalls.Load() != 1 {
		t.Fatalf("reads within the interval: list=%d version=%d, want 1 and 1", runner.listCalls.Load(), runner.versionCalls.Load())
	}
	age := func() {
		el.mu.Lock()
		for _, idx := range el.cache {
			idx.checkedAt = time.Now().Add(-2 * versionCheckInterval)
		}
		el.mu.Unlock()
	}

	age()
	if err := el.handleEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if runner.listCalls.Load() != 1 || runner.versionCalls.Load() != 2 {
		t.Fatalf("unchanged version: list=%d version=%d, want the index kept", runner.listCalls.Load(), runner.versionCalls.Load())
	}

	runner.replace("v2", EventTrigger{WorkflowID: "wf-new", EventName: string(events.OrderCreated)})
	age()
	if err := el.handleEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	runs := runner.runs()
	if runner.listCalls.Load() != 2 || runs[len(runs)-1] != "wf-new" {
		t.Fatalf("changed version: list=%d runs=%v, want a reload that starts wf-new", runner.listCalls.Load(), runs)
	}
}

// A save on this server drops the index at once.
func TestEventListener_InvalidateCacheReloadsAtOnce(t *testing.T) {
	runner := &stubEventRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-old")}
	el := enabledListener(runner)
	event := events.Event{Type: events.OrderCreated, TenantID: "t1", CompanyID: "c1"}
	if err := el.handleEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	runner.replace("v2", EventTrigger{WorkflowID: "wf-new", EventName: string(events.OrderCreated)})
	el.InvalidateCache("t1", "c1")
	if err := el.handleEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if runs := runner.runs(); !slices.Equal(runs, []string{"wf-old", "wf-new"}) {
		t.Fatalf("runs = %v, want wf-old then wf-new", runs)
	}
}

func recordEvent(eventType events.Type, entityType, change, oldStatus, newStatus string) events.Event {
	payload := events.MarkRecordChange(map[string]any{"entity_type": entityType}, change, oldStatus, newStatus)
	return events.Event{Type: eventType, TenantID: "t1", CompanyID: "c1", EntityID: "r-1", Payload: payload}
}

// The generic record triggers match the one event a write marks, filtered by
// record type and the status it moved to; a named trigger still matches its
// own event only.
func TestEventListener_RecordTriggers(t *testing.T) {
	runner := &stubEventRunner{fixedTriggers: &fixedTriggers{version: "v1", triggers: []EventTrigger{
		{WorkflowID: "any-product-status", EventName: string(events.EntityStatusChanged), EntityType: "Product"},
		{WorkflowID: "po-approved-generic", EventName: string(events.EntityStatusChanged), EntityType: "PurchaseOrder", ToStatus: "approved"},
		{WorkflowID: "po-approved-named", EventName: string(events.PurchaseOrderApproved)},
		{WorkflowID: "any-update", EventName: string(events.EntityUpdated)},
		{WorkflowID: "customer-created", EventName: string(events.EntityCreated), EntityType: "customer"},
	}}}
	el := enabledListener(runner)
	cases := []struct {
		name  string
		event events.Event
		want  []string
	}{
		{"product status move", recordEvent(events.ProductUpdated, "Product", events.RecordUpdated, "active", "inactive"), []string{"any-product-status", "any-update"}},
		{"product edit without a status move", recordEvent(events.ProductUpdated, "Product", events.RecordUpdated, "", ""), []string{"any-update"}},
		{"purchase order approved", recordEvent(events.PurchaseOrderApproved, "PurchaseOrder", events.RecordUpdated, "submitted", "approved"), []string{"po-approved-named", "any-update", "po-approved-generic"}},
		{"purchase order sent", recordEvent(events.PurchaseOrderSent, "PurchaseOrder", events.RecordUpdated, "approved", "sent"), []string{"any-update"}},
		{"customer created (record type is case-blind)", recordEvent(events.CustomerCreated, "Customer", events.RecordCreated, "", "active"), []string{"customer-created"}},
		{"an unmarked event is no record change", events.Event{Type: events.StockLow, TenantID: "t1", CompanyID: "c1", Payload: map[string]any{"entity_type": "Product"}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(runner.runs())
			if err := el.handleEvent(context.Background(), tc.event); err != nil {
				t.Fatal(err)
			}
			got := runner.runs()[before:]
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("runs = %v, want %v", got, want)
			}
		})
	}
}

func TestEventKeys(t *testing.T) {
	if got := EventKeys(recordEvent(events.EntityStatusChanged, "Vendor", events.RecordUpdated, "active", "suspended")); !slices.Equal(got, []string{"entity.status_changed", "entity.updated"}) {
		t.Fatalf("generic status event keys = %v", got)
	}
	if got := EventKeys(recordEvent(events.EntityCreated, "Note", events.RecordCreated, "", "")); !slices.Equal(got, []string{"entity.created"}) {
		t.Fatalf("generic create keys = %v", got)
	}
	if got := EventKeys(events.Event{Type: events.SaleCreated}); !slices.Equal(got, []string{"sale.created"}) {
		t.Fatalf("unmarked event keys = %v", got)
	}
}

func TestEventTriggerOf_ReadsTheNodeAndRefusesUnknownEvents(t *testing.T) {
	node := wftypes.Node{Type: ERPEventNodeType, Inputs: []wftypes.Parameter{
		{Name: InputEventName, Value: " entity.status_changed "},
		{Name: InputEntityType, Value: "Product"},
		{Name: InputToStatus, Value: " archived "},
	}}
	got, ok := EventTriggerOf("wf-1", node)
	if !ok || got != (EventTrigger{WorkflowID: "wf-1", EventName: "entity.status_changed", EntityType: "Product", ToStatus: "archived"}) {
		t.Fatalf("trigger = %+v, %v", got, ok)
	}
	node.Inputs[0].Value = "order.approved"
	if _, ok := EventTriggerOf("wf-1", node); ok {
		t.Fatal("an event outside the catalog must not make a trigger")
	}
}

func TestTriggerIdempotencyKey_TracksEventOccurrence(t *testing.T) {
	first := &nodes.ERPTriggerData{
		EventType: "auth.login.succeeded",
		EntityID:  "user-1",
		Timestamp: "2026-09-02T10:00:00.123456Z",
	}
	replayed := *first
	later := *first
	later.Timestamp = "2026-09-02T10:05:00.654321Z"

	firstKey := triggerIdempotencyKey("workflow-1", first)
	if got := triggerIdempotencyKey("workflow-1", &replayed); got != firstKey {
		t.Fatalf("replayed event key=%q want %q", got, firstKey)
	}
	if got := triggerIdempotencyKey("workflow-1", &later); got == firstKey {
		t.Fatalf("later login reused prior execution key %q", got)
	}
}
