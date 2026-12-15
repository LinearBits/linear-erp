package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Hiring writes the application through the raw port; its move to hired is
// still published as the record change, so a workflow on "application → hired"
// starts (and finds the employee it created on the payload).
func TestHireApplicant_PublishesStatusChange(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	crud.Register(types.EntityJobApplication, crud.NewEntityService(types.EntityJobApplication, "test", f.svc.deps))
	var published []events.Event
	f.svc.deps.EventBus.Subscribe(events.EntityStatusChanged, "recruitment-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})
	result, err := hire(f, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "app-1" || e.Payload["entity_type"] != types.EntityJobApplication ||
		e.Payload[events.PayloadOldStatus] != types.ApplicationOffer || e.Payload[events.PayloadNewStatus] != types.ApplicationHired ||
		e.Payload["employee_id"] != result.Employee["id"] {
		t.Fatalf("event = %s %v", e.EntityID, e.Payload)
	}
}
