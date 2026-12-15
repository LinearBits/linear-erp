package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// My reviews lists only the caller's own approved and acknowledged reviews.
func TestGetMyReviews_OnlyTheCallersSettledReviews(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	scoped := func(m map[string]any) map[string]any {
		m["tenant_id"], m["company_id"] = "t1", "c1"
		return m
	}
	repo.Seed("Employee",
		scoped(map[string]any{"id": "emp-me", "user_id": "u1", "full_name": "Me"}),
		scoped(map[string]any{"id": "emp-boss", "user_id": "u2", "full_name": "Boss"}),
	)
	review := func(id, employee, status, periodEnd string) map[string]any {
		return scoped(map[string]any{"id": id, "employee_id": employee, "reviewer_id": "emp-boss", "status": status,
			"review_period_start": "2026-01-01", "review_period_end": periodEnd, "overall_score": 4.0})
	}
	repo.Seed("PerformanceReview",
		review("r-approved", "emp-me", "approved", "2026-06-30"),
		review("r-acked", "emp-me", "acknowledged", "2026-03-31"),
		review("r-draft", "emp-me", "draft", "2026-09-30"),
		review("r-submitted", "emp-me", "submitted", "2026-09-30"),
		review("r-other", "emp-boss", "approved", "2026-06-30"),
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	out, err := svc.GetMyReviews(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	reviews := out.(map[string]any)["reviews"].([]MyReview)
	byID := make(map[string]MyReview, len(reviews))
	for _, review := range reviews {
		byID[review.ID] = review
	}
	if len(byID) != 2 || byID["r-approved"].Status != "approved" || byID["r-acked"].Status != "acknowledged" {
		t.Fatalf("my reviews = %+v, want r-approved and r-acked", reviews)
	}
	approved := byID["r-approved"]
	if approved.ReviewerName != "Boss" || approved.OverallScore == nil || *approved.OverallScore != 4 {
		t.Errorf("review = %+v, want reviewer Boss and score 4", approved)
	}

	// A user without an employee record in the company has no reviews to see.
	unlinked := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-none"})
	if _, err := svc.GetMyReviews(unlinked, nil); err == nil {
		t.Fatal("unlinked user: want an error")
	}
}
