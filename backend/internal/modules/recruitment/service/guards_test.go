package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func guardService(rows map[string]map[string]any) *Service {
	reg := pluginkit.NewServiceRegistry()
	return New(depstest.Complete(pluginkit.ServiceDeps{CRUD: plugincaps.CRUDPort(&memoryCRUD{rows: rows}), Registry: reg}))
}

func TestJobApplicationRequiresPostingInScope(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"JobPosting/post-1":    {"id": "post-1", "status": "active"},
		"JobApplication/app-1": {"id": "app-1", "job_posting_id": "post-1", "status": types.ApplicationApplied},
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	if err := cfg.BeforeCreate(context.Background(), map[string]any{"job_posting_id": "post-1"}); err != nil {
		t.Fatalf("posting in scope rejected: %v", err)
	}
	// The scoped CRUD port returns not-found for another company's posting.
	err := cfg.BeforeUpdate(context.Background(), "app-1", map[string]any{"job_posting_id": "other-company-post"})
	if err == nil || !strings.Contains(err.Error(), "job posting not found") {
		t.Fatalf("foreign posting accepted: %v", err)
	}
}

// A draft, closed or archived posting takes no new application, and one of
// its applications cannot move forward; rejecting it or editing its notes can.
func TestJobApplicationNeedsAnOpenPosting(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"JobPosting/open":      {"id": "open", "name": "Cashier", "status": "active"},
		"JobPosting/draft":     {"id": "draft", "name": "Baker", "status": "draft"},
		"JobPosting/closed":    {"id": "closed", "name": "Driver", "status": "inactive"},
		"JobPosting/archived":  {"id": "archived", "name": "Guard", "status": "active", "archived": true},
		"JobApplication/app-1": {"id": "app-1", "job_posting_id": "closed", "status": types.ApplicationScreening},
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := context.Background()
	if err := cfg.BeforeCreate(ctx, map[string]any{"job_posting_id": "open"}); err != nil {
		t.Fatalf("open posting refused: %v", err)
	}
	for id, want := range map[string]string{"draft": "still a draft", "closed": "is closed", "archived": "is archived"} {
		err := cfg.BeforeCreate(ctx, map[string]any{"job_posting_id": id})
		if err == nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s posting: err = %v, want %q", id, err, want)
		}
	}
	if err := cfg.BeforeUpdate(ctx, "app-1", map[string]any{"job_posting_id": "closed", "status": types.ApplicationInterview}); err == nil {
		t.Error("an application of a closed posting moved forward")
	}
	for _, merged := range []map[string]any{
		{"job_posting_id": "closed", "status": types.ApplicationRejected},
		{"job_posting_id": "closed", "status": types.ApplicationScreening, "description": "called back"},
		{"job_posting_id": "open", "status": types.ApplicationScreening},
	} {
		if err := cfg.BeforeUpdate(ctx, "app-1", merged); err != nil {
			t.Errorf("update %v refused: %v", merged, err)
		}
	}
}

func TestHiredApplicationCannotBeDeleted(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"JobApplication/hired": {"id": "hired", "status": types.ApplicationHired},
		"JobApplication/open":  {"id": "open", "status": types.ApplicationRejected},
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	if err := cfg.BeforeDelete(context.Background(), "hired"); err == nil {
		t.Fatal("hired application was deletable")
	}
	if err := cfg.BeforeDelete(context.Background(), "open"); err != nil {
		t.Fatalf("rejected application not deletable: %v", err)
	}
}

func TestJobApplicationIntakeUsesTheApplicationDateAndCompanyCalendar(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"Company/c1": {"timezone": "Africa/Cairo"},
		"JobPosting/post-1": {
			"id": "post-1", "status": "active", "posted_date": "2026-11-01", "closing_date": "2026-11-30",
		},
	})
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 11, 30, 22, 30, 0, 0, time.UTC)}
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, date := range []string{"", "2026-10-31", "2026-12-01", "2026-12-02"} {
		data := map[string]any{"job_posting_id": "post-1", "candidate_email": "test@example.com", "applied_date": date}
		if err := cfg.BeforeCreate(ctx, data); !apperr.IsBadRequest(err) {
			t.Errorf("applied_date %q: got %v, want validation error", date, err)
		}
	}
	data := map[string]any{"job_posting_id": "post-1", "candidate_email": "test@example.com", "applied_date": "2026-11-30"}
	if err := cfg.BeforeCreate(ctx, data); err != nil {
		t.Fatalf("recording an application received on the closing day: %v", err)
	}
}

// Editing an application's date meets the rules its intake did.
func TestJobApplicationEditKeepsTheApplicationDateRules(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"Company/c1": {"timezone": "Africa/Cairo"},
		"JobPosting/post-1": {
			"id": "post-1", "status": "active", "posted_date": "2026-11-01", "closing_date": "2026-11-30",
		},
		"JobPosting/post-2": {"id": "post-2", "status": "active", "posted_date": "2026-11-20"},
		"JobApplication/app-1": {
			"id": "app-1", "job_posting_id": "post-1", "status": types.ApplicationScreening,
			"applied_date": time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
		},
	})
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	edit := func(changes map[string]any) map[string]any {
		merged := map[string]any{"job_posting_id": "post-1", "status": types.ApplicationScreening, "applied_date": "2026-11-10"}
		for k, v := range changes {
			merged[k] = v
		}
		return merged
	}
	for name, changes := range map[string]map[string]any{
		"in the future":         {"applied_date": "2030-01-01"},
		"before the posting":    {"applied_date": "2026-10-31"},
		"after it closed":       {"applied_date": "2026-12-01"},
		"moved before it opens": {"job_posting_id": "post-2"},
	} {
		if err := cfg.BeforeUpdate(ctx, "app-1", edit(changes)); !apperr.IsBadRequest(err) {
			t.Errorf("%s: got %v, want a validation error", name, err)
		}
	}
	for name, changes := range map[string]map[string]any{
		"unchanged date":       {"description": "called back"},
		"another day in range": {"applied_date": "2026-11-29"},
	} {
		if err := cfg.BeforeUpdate(ctx, "app-1", edit(changes)); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
}

func TestJobApplicationBlocksDuplicateActiveCandidateOnSamePosting(t *testing.T) {
	svc := guardService(map[string]map[string]any{
		"JobPosting/post-1":    {"id": "post-1", "status": "active"},
		"JobPosting/post-2":    {"id": "post-2", "status": "active"},
		"JobApplication/app-1": {"id": "app-1", "job_posting_id": "post-1", "candidate_email": "Candidate@example.com", "status": "interview"},
		"JobApplication/app-2": {"id": "app-2", "job_posting_id": "post-1", "candidate_email": "candidate@example.com", "status": "rejected"},
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := context.Background()
	data := map[string]any{"job_posting_id": "post-1", "candidate_email": "candidate@example.com", "status": "applied"}
	if err := cfg.BeforeCreate(ctx, data); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("duplicate create = %v, want conflict", err)
	}
	if err := cfg.BeforeUpdate(ctx, "app-2", data); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("duplicate reopening = %v, want conflict", err)
	}
	data["job_posting_id"] = "post-2"
	if err := cfg.BeforeCreate(ctx, data); err != nil {
		t.Fatalf("application for another job: %v", err)
	}
}

func TestHiredApplicationRetainsCandidateAndPosting(t *testing.T) {
	stored := map[string]any{"id": "app-1", "job_posting_id": "post-1", "candidate_email": "candidate@example.com", "candidate_name": "Candidate", "status": "hired"}
	svc := guardService(map[string]map[string]any{
		"JobPosting/post-1":    {"id": "post-1", "status": "active"},
		"JobApplication/app-1": stored,
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := context.Background()
	for _, field := range []string{"job_posting_id", "candidate_email", "candidate_name"} {
		merged := make(map[string]any)
		for k, v := range stored {
			merged[k] = v
		}
		merged[field] = "changed"
		if err := cfg.BeforeUpdate(ctx, "app-1", merged); apperr.ToCode(err) != apperr.CodeConflict {
			t.Errorf("editing %s after hire = %v, want conflict", field, err)
		}
	}
	stored["description"] = "References verified"
	if err := cfg.BeforeUpdate(ctx, "app-1", stored); err != nil {
		t.Fatalf("editing application notes: %v", err)
	}
}

func TestJobPostingRangesUseTheMergedRecord(t *testing.T) {
	cfg := crud.EntityConfig{}
	guardService(nil).JobPostingConfig()(&cfg)
	cases := []struct {
		name    string
		merged  map[string]any
		wantErr bool
	}{
		{"salary in order", map[string]any{"salary_min": 1000.0, "salary_max": 2000.0}, false},
		{"salary inverted", map[string]any{"salary_min": 3000.0, "salary_max": 2000.0}, true},
		{"one salary side", map[string]any{"salary_min": 3000.0, "salary_max": nil}, false},
		{"closing before posting", map[string]any{"posted_date": "2026-09-10", "closing_date": "2026-09-01"}, true},
		{"closing after posting", map[string]any{"posted_date": "2026-09-01", "closing_date": "2026-09-30"}, false},
	}
	for _, tc := range cases {
		err := cfg.BeforeUpdate(context.Background(), "post-1", tc.merged)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err=%v wantErr=%v", tc.name, err, tc.wantErr)
		}
	}
}

// A save may carry one side of a range: it is checked against the stored
// other side through the real update path.
func TestJobPostingUpdateChecksTheStoredRanges(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(types.EntityJobPosting, map[string]any{
		"id": "post-1", "tenant_id": "t1", "company_id": "c1", "name": "Cashier", "status": "draft",
		"posted_date": "2026-09-01", "closing_date": "2026-09-30", "salary_min": 1000.0, "salary_max": 2000.0,
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry()})
	cfg := crud.EntityConfig{EntityName: types.EntityJobPosting, Module: "recruitment"}
	New(deps).JobPostingConfig()(&cfg)
	postings := crud.NewCompositeServiceFromDeps(cfg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	for _, patch := range []map[string]any{
		{"closing_date": "2026-08-15"},
		{"posted_date": "2026-10-01"},
		{"salary_max": 500.0},
		{"salary_min": 2500.0},
	} {
		if _, err := postings.Update(ctx, "post-1", patch); !apperr.IsBadRequest(err) {
			t.Errorf("patch %v: err = %v, want a validation error", patch, err)
		}
	}
	if _, err := postings.Update(ctx, "post-1", map[string]any{"closing_date": "2026-10-15"}); err != nil {
		t.Fatalf("extending the posting: %v", err)
	}
}

func TestHiredApplicationAllowsCaseInsensitiveCandidateEmail(t *testing.T) {
	stored := map[string]any{
		"id":              "app-1",
		"job_posting_id":  "post-1",
		"candidate_email": "Mona@Example.com",
		"candidate_name":  "Mona Adel",
		"status":          types.ApplicationHired,
	}
	svc := guardService(map[string]map[string]any{
		"JobPosting/post-1":    {"id": "post-1", "status": "active"},
		"JobApplication/app-1": stored,
	})
	cfg := crud.EntityConfig{}
	svc.JobApplicationConfig()(&cfg)
	ctx := context.Background()

	sameEmail := map[string]any{
		"id":              "app-1",
		"job_posting_id":  "post-1",
		"candidate_email": "mona@example.com",
		"candidate_name":  "Mona Adel",
		"status":          types.ApplicationHired,
	}
	if err := cfg.BeforeUpdate(ctx, "app-1", sameEmail); err != nil {
		t.Fatalf("case-insensitive candidate_email echo on hired application rejected: %v", err)
	}

	diffEmail := map[string]any{
		"id":              "app-1",
		"job_posting_id":  "post-1",
		"candidate_email": "other@example.com",
		"candidate_name":  "Mona Adel",
		"status":          types.ApplicationHired,
	}
	if err := cfg.BeforeUpdate(ctx, "app-1", diffEmail); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("changed candidate_email on hired application = %v, want conflict", err)
	}
}
