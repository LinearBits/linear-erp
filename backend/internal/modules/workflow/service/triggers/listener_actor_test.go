package triggers

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// actorRunner records the scope and trigger data each run is queued with.
type actorRunner struct {
	*fixedTriggers
	mu       sync.Mutex
	scopes   []tenant.Scope
	triggers []nodes.ERPTriggerData
}

func (r *actorRunner) QueueERPTrigger(ctx context.Context, _ string, trigger nodes.ERPTriggerData, _ events.WorkflowOrigin, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scopes = append(r.scopes, tenant.FromContext(ctx))
	r.triggers = append(r.triggers, trigger)
	return nil
}

func (r *actorRunner) waitForRun(t *testing.T) (tenant.Scope, nodes.ERPTriggerData) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		if len(r.triggers) > 0 {
			scope, trigger := r.scopes[0], r.triggers[0]
			r.mu.Unlock()
			return scope, trigger
		}
		r.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the event did not queue a run of the workflow")
	return tenant.Scope{}, nodes.ERPTriggerData{}
}

// An event caused by one user must start another user's private workflow: the
// run is queued under a scope that carries no user (so no lookup made for it
// is filtered by the actor's visibility) and the actor reaches the workflow as
// trigger data. The queue worker's side of the same rule is covered by
// TestQueuedERPTriggerRunsAsTheOwnerNotTheActor in service/workflow.
func TestEventListener_ActorIsDataNotTheRunUser(t *testing.T) {
	runner := &actorRunner{fixedTriggers: triggersOn(events.OrderCreated, "wf-private")}
	runner.names = TriggerNames{ActorEmail: "cashier@noor.test", ActorName: "Nine Cashier", TenantName: "Noor Shop"}
	bus := events.NewBus()
	el := NewEventListener(runner, bus).WithPluginEnabled(func(context.Context, string, string) (bool, error) { return true, nil })
	el.Start(context.Background())
	defer el.Stop()

	bus.Publish(context.Background(), events.Event{
		Type: events.OrderCreated, TenantID: "t1", CompanyID: "c1",
		ActorID: "cashier-9", EntityID: "order-1",
		Payload: map[string]any{"entity_type": "SalesOrder", "total": "10.00"},
	})

	scope, trigger := runner.waitForRun(t)
	if scope.UserID != "" {
		t.Fatalf("queue scope user = %q, want none: the actor's visibility must not apply to the workflow lookup", scope.UserID)
	}
	if scope.TenantID != "t1" || scope.CompanyID != "c1" {
		t.Fatalf("queue scope = %+v, want the event's tenant and company", scope)
	}
	if trigger.ActorID != "cashier-9" {
		t.Fatalf("trigger actor = %q, want the user who caused the event", trigger.ActorID)
	}
	if trigger.ActorEmail != "cashier@noor.test" || trigger.ActorName != "Nine Cashier" || trigger.TenantName != "Noor Shop" {
		t.Fatalf("trigger names = %q %q %q, want the actor's email and name and the workspace name", trigger.ActorEmail, trigger.ActorName, trigger.TenantName)
	}
	if trigger.Payload[PayloadActorID] != "cashier-9" || trigger.Payload[PayloadEntityID] != "order-1" ||
		trigger.Payload[PayloadEntityType] != "SalesOrder" || trigger.Payload["total"] != "10.00" {
		t.Fatalf("trigger payload = %v, want the emitter's payload plus actor and entity keys", trigger.Payload)
	}
}

func TestTriggerPayload_HasTheSameKeysForEveryEvent(t *testing.T) {
	cases := []struct {
		name  string
		event events.Event
		want  map[string]any
	}{
		{
			name:  "event without a payload",
			event: events.Event{EntityID: "e-1", ActorID: "u-1"},
			want:  map[string]any{PayloadEntityID: "e-1", PayloadEntityType: "", PayloadActorID: "u-1"},
		},
		{
			name:  "system event without an actor",
			event: events.Event{EntityID: "inv-1", Payload: map[string]any{"entity_type": "Invoice", "days_overdue": 3}},
			want:  map[string]any{PayloadEntityID: "inv-1", PayloadEntityType: "Invoice", PayloadActorID: "", "days_overdue": 3},
		},
		{
			name:  "a record named by another field gets a name",
			event: events.Event{EntityID: "c-1", Payload: map[string]any{"full_name": "Mona Ali", "title": "Ms"}},
			want:  map[string]any{PayloadEntityID: "c-1", PayloadEntityType: "", PayloadActorID: "", "full_name": "Mona Ali", "title": "Ms", PayloadName: "Mona Ali"},
		},
		{
			name:  "the emitter's own name wins",
			event: events.Event{EntityID: "p-1", Payload: map[string]any{"name": "Espresso", "title": "Hot drink"}},
			want:  map[string]any{PayloadEntityID: "p-1", PayloadEntityType: "", PayloadActorID: "", "name": "Espresso", "title": "Hot drink"},
		},
		{
			name:  "emitter values win",
			event: events.Event{EntityID: "row-1", ActorID: "u-1", Payload: map[string]any{"entity_id": "sale-7", "actor_id": "u-2"}},
			want:  map[string]any{PayloadEntityID: "sale-7", PayloadEntityType: "", PayloadActorID: "u-2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := len(tc.event.Payload)
			got := TriggerPayload(tc.event)
			if len(got) != len(tc.want) {
				t.Fatalf("payload = %v, want %v", got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Fatalf("payload[%q] = %v, want %v (payload %v)", k, got[k], v, got)
				}
			}
			if len(tc.event.Payload) != original {
				t.Fatalf("the event's own payload was modified: %v", tc.event.Payload)
			}
		})
	}
}

func TestTriggerScope_NeverCarriesTheActor(t *testing.T) {
	wf := wftypes.Workflow{TenantID: "t1", CompanyID: "c1"}
	cases := map[string]*nodes.ERPTriggerData{
		"actor present": {ActorID: "user-7"},
		"no actor":      {},
		"nil trigger":   nil,
	}
	for name, trigger := range cases {
		t.Run(name, func(t *testing.T) {
			got := TriggerScope(wf, trigger)
			if got.UserID != "" {
				t.Fatalf("scope user = %q, want none", got.UserID)
			}
			if got.TenantID != "t1" || got.CompanyID != "c1" {
				t.Fatalf("scope = %+v, want the workflow's tenant and company", got)
			}
		})
	}
}
