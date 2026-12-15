package workflow

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type stubEventRunner struct {
	mu        sync.Mutex
	workflows []wftypes.Workflow
	version   int
	queued    []string
}

// ListEventTriggers reads the triggers of the enabled workflows, as the
// narrow query does.
func (s *stubEventRunner) ListEventTriggers(context.Context) ([]workflowtriggers.EventTrigger, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []workflowtriggers.EventTrigger
	for _, wf := range s.workflows {
		if !wf.Enabled {
			continue
		}
		for _, node := range wf.Nodes {
			if t, ok := workflowtriggers.EventTriggerOf(wf.ID, node); ok {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

func (s *stubEventRunner) WorkflowsVersion(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strconv.Itoa(s.version), nil
}

func (s *stubEventRunner) TriggerNames(context.Context, string) (workflowtriggers.TriggerNames, error) {
	return workflowtriggers.TriggerNames{}, nil
}

// setEnabled stands for a save of the stored workflow: what the next read returns.
func (s *stubEventRunner) setEnabled(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workflows[0].Enabled = enabled
	s.version++
}

func (s *stubEventRunner) QueueERPTrigger(_ context.Context, workflowID string, _ nodes.ERPTriggerData, _ events.WorkflowOrigin, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queued = append(s.queued, workflowID)
	return nil
}

func (s *stubEventRunner) RecordSkippedERPTrigger(context.Context, string, nodes.ERPTriggerData, string, string) error {
	return nil
}

func (s *stubEventRunner) queuedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.queued))
	copy(out, s.queued)
	return out
}

func TestEventListener_BusQueuesMatchingWorkflow(t *testing.T) {

	bus := events.NewBus()
	stub := &stubEventRunner{
		workflows: []wftypes.Workflow{{
			ID:        "wf-sale-created",
			Enabled:   true,
			TenantID:  "tenant-1",
			CompanyID: "company-1",
			Nodes: []wftypes.Node{{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}},
			}},
		}, {
			ID:        "wf-stock-low",
			Enabled:   true,
			TenantID:  "tenant-1",
			CompanyID: "company-1",
			Nodes: []wftypes.Node{{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "stock.low"}},
			}},
		}},
	}
	el := NewEventListener(stub, bus).
		WithPluginEnabled(func(_ context.Context, _, _ string) (bool, error) { return true, nil })
	el.Start(context.Background())

	bus.Publish(context.Background(), events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		ActorID:   "user-1",
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ids := stub.queuedIDs(); len(ids) == 1 && ids[0] == "wf-sale-created" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("queued = %+v, want [wf-sale-created]", stub.queuedIDs())
}

func TestEventListener_SkipsDisabledWorkflow(t *testing.T) {

	bus := events.NewBus()
	stub := &stubEventRunner{
		workflows: []wftypes.Workflow{{
			ID:        "wf-disabled",
			Enabled:   false,
			TenantID:  "tenant-1",
			CompanyID: "company-1",
			Nodes: []wftypes.Node{{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}},
			}},
		}},
	}
	el := NewEventListener(stub, bus).
		WithPluginEnabled(func(_ context.Context, _, _ string) (bool, error) { return true, nil })
	el.Start(context.Background())
	bus.Publish(context.Background(), events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
	})

	time.Sleep(100 * time.Millisecond)
	if got := stub.queuedIDs(); len(got) != 0 {
		t.Fatalf("expected no queued runs for disabled workflow, got %+v", got)
	}
}

func TestEventListener_SkipsWorkflowWithEmptyID(t *testing.T) {

	bus := events.NewBus()
	stub := &stubEventRunner{
		workflows: []wftypes.Workflow{{
			ID:        "",
			Enabled:   true,
			TenantID:  "tenant-1",
			CompanyID: "company-1",
			Nodes: []wftypes.Node{{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}},
			}},
		}},
	}
	el := NewEventListener(stub, bus).
		WithPluginEnabled(func(_ context.Context, _, _ string) (bool, error) { return true, nil })
	el.Start(context.Background())
	bus.Publish(context.Background(), events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
	})

	time.Sleep(100 * time.Millisecond)
	if got := stub.queuedIDs(); len(got) != 0 {
		t.Fatalf("expected no queued runs for empty workflow id, got %+v", got)
	}
}

func TestEventListener_SkipsWorkflowWithWhitespaceID(t *testing.T) {

	bus := events.NewBus()
	stub := &stubEventRunner{
		workflows: []wftypes.Workflow{{
			ID:        "   ",
			Enabled:   true,
			TenantID:  "tenant-1",
			CompanyID: "company-1",
			Nodes: []wftypes.Node{{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}},
			}},
		}},
	}
	el := NewEventListener(stub, bus).
		WithPluginEnabled(func(_ context.Context, _, _ string) (bool, error) { return true, nil })
	el.Start(context.Background())
	bus.Publish(context.Background(), events.Event{
		Type:      events.SaleCreated,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
	})

	time.Sleep(100 * time.Millisecond)
	if got := stub.queuedIDs(); len(got) != 0 {
		t.Fatalf("expected no queued runs for whitespace workflow id, got %+v", got)
	}
}

// A save or a toggle takes effect on the next event this server handles, not
// when the listener's workflow cache expires: every write path notifies the
// service hook (NotifyScheduleChange), which AttachScheduler points at the
// listener's cache. Other servers still see the change after workflowCacheTTL.
func TestAttachScheduler_SaveTakesEffectOnTheNextEvent(t *testing.T) {
	bus := events.NewBus()
	stub := &stubEventRunner{workflows: []wftypes.Workflow{{
		ID:        "wf-customer",
		Enabled:   false,
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		Nodes: []wftypes.Node{{
			Type:   "receive-erp-event",
			Inputs: []wftypes.Parameter{{Name: "eventName", Value: "customer.created"}},
		}},
	}}}
	el := NewEventListener(stub, bus).
		WithPluginEnabled(func(_ context.Context, _, _ string) (bool, error) { return true, nil })
	el.Start(context.Background())
	defer el.Stop()
	svc := &Service{}
	svc.AttachScheduler(&Runtime{EventListener: el})

	customerCreated := func() {
		t.Helper()
		bus.Publish(context.Background(), events.Event{
			Type: events.CustomerCreated, TenantID: "tenant-1", CompanyID: "company-1",
		})
		time.Sleep(100 * time.Millisecond)
	}
	saved := func(enabled bool) {
		stub.setEnabled(enabled)
		// What UpdateWorkflow, SetEnabled and DeleteWorkflow call once the write committed.
		svc.onScheduleChange("wf-customer", "tenant-1", "company-1", "", !enabled)
	}

	customerCreated()
	if got := stub.queuedIDs(); len(got) != 0 {
		t.Fatalf("a workflow that is off was queued: %+v", got)
	}

	saved(true)
	customerCreated()
	if got := stub.queuedIDs(); len(got) != 1 || got[0] != "wf-customer" {
		t.Fatalf("after turning it on, queued = %+v, want [wf-customer] on the very next event", got)
	}

	saved(false)
	customerCreated()
	if got := stub.queuedIDs(); len(got) != 1 {
		t.Fatalf("after turning it off, queued = %+v, want no further run", got)
	}
}
