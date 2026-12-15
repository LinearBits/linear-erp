package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// An enrolment's lifecycle is written through the raw port; the move is still
// published as the record change, so a workflow on "enrolment → in progress"
// starts.
func TestStartEnrollment_PublishesStatusChange(t *testing.T) {
	deps, _ := depstest.Stored(t, trainingtypes.EntityTrainingEnrollment, map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "employee_id": "emp-1", "course_id": "crs-1",
		"status": "assigned", "enrolled_at": "2026-09-01",
	})
	deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)}
	var published []events.Event
	deps.EventBus.Subscribe(events.EntityStatusChanged, "training-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	if _, err := New(deps).StartEnrollment(ctx, map[string]any{"id": "e1"}); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "e1" || e.Payload["entity_type"] != trainingtypes.EntityTrainingEnrollment ||
		e.Payload[events.PayloadOldStatus] != "assigned" || e.Payload[events.PayloadNewStatus] != "in_progress" {
		t.Fatalf("event = %s %v", e.EntityID, e.Payload)
	}
}
