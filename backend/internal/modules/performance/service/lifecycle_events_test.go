package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A review's lifecycle is written through the raw port; the move is still
// published as the record change, so a workflow on "review → submitted" starts.
func TestSubmitReview_PublishesStatusChange(t *testing.T) {
	deps, repo := depstest.Stored(t, performancetypes.EntityPerformanceReview, map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "employee_id": "emp-x", "reviewer_id": "emp-rev",
		"status": "draft", "overall_score": 4.0, "review_date": "2026-09-30",
	})
	repo.Seed("Employee", map[string]any{"id": "emp-rev", "tenant_id": "t1", "company_id": "c1", "user_id": "u-rev"})
	var published []events.Event
	deps.EventBus.Subscribe(events.EntityStatusChanged, "performance-test", func(_ context.Context, e events.Event) error {
		published = append(published, e)
		return nil
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-rev"})
	if _, err := New(deps).SubmitReview(ctx, map[string]any{"id": "r1"}); err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("entity.status_changed events = %d, want 1", len(published))
	}
	e := published[0]
	if e.EntityID != "r1" || e.Payload["entity_type"] != performancetypes.EntityPerformanceReview ||
		e.Payload[events.PayloadOldStatus] != "draft" || e.Payload[events.PayloadNewStatus] != "submitted" {
		t.Fatalf("event = %s %v", e.EntityID, e.Payload)
	}
}

// A review submitted without a date is dated the company's day, not the server's.
func TestSubmitReview_DatesTheReviewOnTheCompanyDay(t *testing.T) {
	deps, repo := depstest.Stored(t, performancetypes.EntityPerformanceReview, map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "employee_id": "emp-x", "reviewer_id": "emp-rev",
		"status": "draft", "overall_score": 4.0,
	})
	repo.Seed("Employee", map[string]any{"id": "emp-rev", "tenant_id": "t1", "company_id": "c1", "user_id": "u-rev"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Asia/Tokyo"})
	// 01:30 on 13 December in Tokyo is still 12 December in UTC.
	deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 12, 12, 16, 30, 0, 0, time.UTC)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-rev"})
	if _, err := New(deps).SubmitReview(ctx, map[string]any{"id": "r1"}); err != nil {
		t.Fatal(err)
	}
	row, err := deps.CRUD.Get(ctx, performancetypes.EntityPerformanceReview, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.AsString(row["review_date"]); got != "2026-12-13" {
		t.Fatalf("review_date = %q, want the company's day 2026-12-13", got)
	}
}
