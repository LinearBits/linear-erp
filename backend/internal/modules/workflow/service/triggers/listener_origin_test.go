package triggers

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type originRunner struct {
	*fixedTriggers
	mu      sync.Mutex
	origins []events.WorkflowOrigin
	runs    atomic.Int32
}

func (r *originRunner) QueueERPTrigger(_ context.Context, _ string, _ nodes.ERPTriggerData, origin events.WorkflowOrigin, _ string) error {
	r.mu.Lock()
	r.origins = append(r.origins, origin)
	r.mu.Unlock()
	r.runs.Add(1)
	return nil
}

func originPayload(t *testing.T, o events.WorkflowOrigin) map[string]any {
	t.Helper()
	p := map[string]any{}
	events.StampWorkflowOrigin(events.WithWorkflowOrigin(context.Background(), o), p)
	b, _ := json.Marshal(p) // outbox JSON round-trip
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func TestEventListener_StopsWorkflowTriggerLoops(t *testing.T) {
	runner := &originRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-a")}
	bus := events.NewBus()
	el := NewEventListener(runner, bus).WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
	el.Start(context.Background())
	defer el.Stop()

	publish := func(payload map[string]any) {
		bus.Publish(context.Background(), events.Event{Type: events.OrderCreated, TenantID: "t1", CompanyID: "c1", Payload: payload})
	}
	publish(nil)                                                                                       // user action: runs, depth 1
	publish(originPayload(t, events.WorkflowOrigin{WorkflowID: "wf-a", Depth: 1}))                     // own write: skipped
	publish(originPayload(t, events.WorkflowOrigin{WorkflowID: "wf-b", Depth: 1}))                     // other workflow: runs, depth 2
	publish(originPayload(t, events.WorkflowOrigin{WorkflowID: "wf-b", Depth: maxWorkflowEventDepth})) // too deep: skipped

	deadline := time.Now().Add(2 * time.Second)
	for runner.runs.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.origins) != 2 {
		t.Fatalf("runs=%d want 2 (origins %+v)", len(runner.origins), runner.origins)
	}
	depths := map[int]bool{}
	for _, o := range runner.origins {
		if o.WorkflowID != "wf-a" {
			t.Fatalf("run origin %+v", o)
		}
		depths[o.Depth] = true
	}
	if !depths[1] || !depths[2] {
		t.Fatalf("depths=%v", depths)
	}
	// The too-deep event starts nothing, but wf-a gets a skipped run that
	// says why; the own-write event (wf-a's own) leaves no trace at all.
	skipped := runner.skippedRuns()
	if len(skipped) != 1 || skipped[0].workflowID != "wf-a" || skipped[0].trigger.EventType != string(events.OrderCreated) || skipped[0].dedupKey == "" {
		t.Fatalf("skipped traces = %+v, want one for wf-a with the event", skipped)
	}
	if !strings.Contains(skipped[0].reason, "Skipped to stop a loop") || !strings.Contains(skipped[0].reason, "chain of 3 workflow runs") {
		t.Fatalf("skip reason = %q", skipped[0].reason)
	}
}
