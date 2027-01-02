package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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

type reviewReads struct {
	plugincaps.CRUDPort
	rows    []map[string]any
	lookups int
	gets    int
	ids     []string
	readErr error
}

func (r *reviewReads) QueryEntityData(context.Context, string, plugincaps.QueryPageParams) ([]map[string]any, error) {
	return r.rows, nil
}

func (r *reviewReads) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	r.gets++
	return r.CRUDPort.Get(ctx, entity, id)
}

func (r *reviewReads) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	r.lookups++
	r.ids = slices.Clone(filters["id"].(map[string]any)["$in"].([]string))
	if r.readErr != nil {
		return nil, r.readErr
	}
	return r.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

func TestGetMyReviewsBatchesOnlyVisibleReviewers(t *testing.T) {
	t.Parallel()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "me", "tenant_id": "t1", "company_id": "c1", "user_id": "u1"},
		map[string]any{"id": "former", "tenant_id": "t1", "company_id": "c1", "full_name": "Former", "archived": true},
		map[string]any{"id": "current", "tenant_id": "t1", "company_id": "c1", "full_name": "Current"},
		map[string]any{"id": "foreign", "tenant_id": "t1", "company_id": "c2", "full_name": "Outside"},
	)
	reads := &reviewReads{CRUDPort: crud.NewCRUDPort(repo), rows: []map[string]any{
		{"id": "1", "employee_id": "me", "reviewer_id": "former", "status": "approved"},
		{"id": "2", "employee_id": "me", "reviewer_id": "current", "status": "acknowledged"},
		{"id": "3", "employee_id": "me", "reviewer_id": "former", "status": "approved"},
		{"id": "4", "employee_id": "me", "reviewer_id": "missing", "status": "approved"},
		{"id": "5", "employee_id": "me", "reviewer_id": "foreign", "status": "approved"},
		{"employee_id": "someone-else", "reviewer_id": "hidden", "status": "approved"},
		{"employee_id": "me", "reviewer_id": "hidden", "status": "draft"},
	}}
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: reads}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	out, err := svc.GetMyReviews(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(reads.ids)
	if reads.gets != 0 || reads.lookups != 1 || !slices.Equal(reads.ids, []string{"current", "foreign", "former", "missing"}) {
		t.Fatalf("reviewer gets = %d, batches = %d, ids = %v", reads.gets, reads.lookups, reads.ids)
	}
	var names []string
	for _, review := range out.(map[string]any)["reviews"].([]MyReview) {
		names = append(names, review.ReviewerName)
	}
	if !slices.Equal(names, []string{"Former", "Current", "Former", "", ""}) {
		t.Fatalf("reviewer names in review order = %v", names)
	}
	reads.readErr = errors.New("employee read failed")
	if _, err := svc.GetMyReviews(ctx, nil); !errors.Is(err, reads.readErr) {
		t.Fatalf("reviewer lookup error = %v", err)
	}
	reads.rows = reads.rows[5:]
	if _, err := svc.GetMyReviews(ctx, nil); err != nil || reads.lookups != 2 {
		t.Fatalf("hidden reviews triggered a lookup: count=%d, err=%v", reads.lookups, err)
	}
	reads.rows = []map[string]any{{"employee_id": "me", "status": "approved", "reviewer_id": " "}}
	if _, err := svc.GetMyReviews(ctx, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("empty reviewer ID error = %v", err)
	}
}

func TestGetMyReviews_RejectsCustomerOrIncompleteScopeAndArchivedEmployee(t *testing.T) {
	t.Parallel()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-arch", "tenant_id": "t1", "company_id": "c1", "archived": true},
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))

	for name, scope := range map[string]tenant.Scope{
		"customer":      {TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "customer", CustomerID: "cust-1"},
		"missing user":  {TenantID: "t1", CompanyID: "c1", EmployeeID: "emp-arch"},
		"missing comp":  {TenantID: "t1", UserID: "u1"},
		"missing ten":   {CompanyID: "c1", UserID: "u1"},
	} {
		if _, err := svc.GetMyReviews(tenant.WithScope(t.Context(), scope), nil); !apperr.IsForbidden(err) {
			t.Errorf("%s: err = %v, want Forbidden", name, err)
		}
	}

	archCtx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-other", EmployeeID: "emp-arch"})
	if id, err := callerEmployeeID(archCtx, svc.deps.CRUD); err != nil || id != "" {
		t.Fatalf("archived EmployeeID fallback = %q, %v; want empty", id, err)
	}
	if err := requireEmployee(archCtx, svc.deps.CRUD, "emp-arch", "employee_id"); !apperr.IsBadRequest(err) {
		t.Fatalf("requireEmployee(archived) = %v, want validation error", err)
	}
}
