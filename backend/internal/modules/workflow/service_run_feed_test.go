package workflow

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

type capturingOutbox struct {
	mu     sync.Mutex
	events []events.Event
}

func (o *capturingOutbox) Enqueue(_ context.Context, event events.Event) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, event)
	return nil
}

func runEndedEvent() workflowsvc.RunEvent {
	return workflowsvc.RunEvent{
		Type: workflowsvc.RunFailedEvent, TenantID: unitTenant, CompanyID: unitCompany, ExecutionID: "exec-1",
		Payload: map[string]any{"execution_id": "exec-1", "workflow_id": "wf-1", "status": "error", "error": "smtp down"},
	}
}

// The run events the manifest declares reach the event bus: through the
// outbox when the module has one, so a subscriber that fails is retried, and
// straight onto the bus otherwise. The event is about the execution entity.
func TestRunFeed_PublishesTheRunEvents(t *testing.T) {
	for _, declared := range []string{workflowsvc.RunCompletedEvent, workflowsvc.RunFailedEvent} {
		found := false
		for _, published := range workflowManifest.Events.Publishes {
			found = found || published == declared
		}
		if !found {
			t.Fatalf("%s is raised but the manifest does not declare it: %v", declared, workflowManifest.Events.Publishes)
		}
	}

	outbox := &capturingOutbox{}
	bus := events.NewBus()
	var onBus []events.Event
	bus.Subscribe("*", "test.run_events", func(_ context.Context, event events.Event) error {
		onBus = append(onBus, event)
		return nil
	})

	if err := (runFeed{bus: bus, outbox: outbox}).RunEnded(unitCompanyCtx(), runEndedEvent()); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 || len(onBus) != 0 {
		t.Fatalf("with an outbox the event must be enqueued, not published inline: outbox=%d bus=%d", len(outbox.events), len(onBus))
	}
	event := outbox.events[0]
	if event.Type != events.Type(workflowsvc.RunFailedEvent) || event.TenantID != unitTenant || event.CompanyID != unitCompany || event.EntityID != "exec-1" {
		t.Fatalf("event = %+v", event)
	}
	want := map[string]any{
		"execution_id": "exec-1", "workflow_id": "wf-1", "status": "error", "error": "smtp down",
		"entity_type": runEventEntityType,
	}
	if !reflect.DeepEqual(event.Payload, want) {
		t.Fatalf("payload = %#v, want %#v", event.Payload, want)
	}

	if err := (runFeed{bus: bus}).RunEnded(unitCompanyCtx(), runEndedEvent()); err != nil {
		t.Fatal(err)
	}
	if len(onBus) != 1 || onBus[0].Type != events.Type(workflowsvc.RunFailedEvent) || onBus[0].EntityID != "exec-1" {
		t.Fatalf("without an outbox the event goes onto the bus: %+v", onBus)
	}
}

// The run service of the module is wired to the feed, so every run it executes
// is announced and raises its event.
func TestWorkflowServiceIsWiredToTheRunFeed(t *testing.T) {
	outbox := &capturingOutbox{}
	s := newUnitService()
	s.runFeed = runFeed{outbox: outbox}
	feed, ok := s.workflowSvcConfig().RunFeed.(runFeed)
	if !ok || feed.outbox != events.OutboxWriter(outbox) {
		t.Fatalf("RunFeed = %#v", s.workflowSvcConfig().RunFeed)
	}
	// An update for a workflow nobody watches is dropped without blocking.
	feed.RunUpdated(workflowsvc.RunUpdate{TenantID: unitTenant, ExecutionID: "exec-1", WorkflowID: "wf-nobody", Status: "executing"})
}
