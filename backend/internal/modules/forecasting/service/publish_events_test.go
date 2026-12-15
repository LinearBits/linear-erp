package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A model is written through the raw port; its move to published is still
// published as the record change, so a workflow on "forecast → published"
// starts.
func TestPublishForecast_PublishesStatusChange(t *testing.T) {
	deps, _ := depstest.Stored(t, forecastingtypes.EntityForecastModel, map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "name": "Rice demand", "status": StatusTrained,
	})
	var published []events.Event
	deps.EventBus.Subscribe(events.EntityStatusChanged, "forecasting-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	if _, err := New(deps).PublishForecast(ctx, ModelRef{ID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "m1" || e.Payload["entity_type"] != forecastingtypes.EntityForecastModel ||
		e.Payload[events.PayloadOldStatus] != StatusTrained || e.Payload[events.PayloadNewStatus] != StatusPublished ||
		e.Payload["name"] != "Rice demand" {
		t.Fatalf("event = %s %v", e.EntityID, e.Payload)
	}
}
