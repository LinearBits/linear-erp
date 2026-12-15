package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Terminating an enrolment writes through the raw port; the move is still
// published as the record change, so a workflow on "enrolment → terminated"
// starts.
func TestTerminateEnrollment_PublishesStatusChange(t *testing.T) {
	deps, _ := depstest.Stored(t, benefitstypes.EntityBenefitEnrollment, map[string]any{
		"id": "b1", "tenant_id": "t1", "company_id": "c1", "employee_id": "emp-1", "plan_id": "pl-1",
		"status": "active", "enrollment_date": "2026-01-01",
	})
	var published []events.Event
	deps.EventBus.Subscribe(events.EntityStatusChanged, "benefits-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	if _, err := New(deps).TerminateEnrollment(ctx, map[string]any{"id": "b1", "end_date": "2026-10-01", "reason": "Left the company"}); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "b1" || e.Payload["entity_type"] != benefitstypes.EntityBenefitEnrollment ||
		e.Payload[events.PayloadOldStatus] != "active" || e.Payload[events.PayloadNewStatus] != "terminated" ||
		e.Payload["termination_reason"] != "Left the company" {
		t.Fatalf("event = %s %v", e.EntityID, e.Payload)
	}
}
