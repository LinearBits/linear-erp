package service

import (
	"context"
	"testing"
	"time"

	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func externalProgressService(t *testing.T, row map[string]any) (*Service, context.Context) {
	t.Helper()
	deps, repo := depstest.Stored(t, trainingtypes.EntityTrainingEnrollment, row)
	repo.Seed(trainingtypes.EntityTrainingCourse, map[string]any{
		"id": "crs-1", "tenant_id": "t1", "company_id": "c1", "course_code": "LEARN:go", "status": "active",
	})
	deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)}
	return New(deps), tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
}

func enrolment(status, enrolled string) map[string]any {
	return map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "employee_id": "emp-1", "course_id": "crs-1",
		"status": status, "enrolled_at": enrolled,
	}
}

func day(s string) *time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return &d
}

func TestApplyExternalProgressStartsOnTheLearnerDay(t *testing.T) {
	svc, ctx := externalProgressService(t, enrolment("assigned", "2026-09-01"))
	outcome, err := svc.ApplyExternalProgress(ctx, "e1", ExternalProgress{StartedAt: day("2026-09-10")})
	if err != nil || outcome != ExternalProgressStarted {
		t.Fatalf("outcome = %q, %v", outcome, err)
	}
	row, _ := svc.deps.CRUD.Get(ctx, trainingtypes.EntityTrainingEnrollment, "e1")
	if conv.AsString(row["status"]) != "in_progress" || conv.AsString(row["started_at"]) != "2026-09-10" {
		t.Fatalf("row = %v", row)
	}

	outcome, err = svc.ApplyExternalProgress(ctx, "e1", ExternalProgress{StartedAt: day("2026-09-12")})
	if err != nil || outcome != ExternalProgressUnchanged {
		t.Fatalf("a second start changes nothing: %q, %v", outcome, err)
	}
}

func TestApplyExternalProgressCompletesNoEarlierThanTheEnrolment(t *testing.T) {
	svc, ctx := externalProgressService(t, enrolment("assigned", "2026-09-01"))
	outcome, err := svc.ApplyExternalProgress(ctx, "e1", ExternalProgress{StartedAt: day("2026-06-01"), CompletedAt: day("2026-06-20")})
	if err != nil || outcome != ExternalProgressCompleted {
		t.Fatalf("outcome = %q, %v", outcome, err)
	}
	row, _ := svc.deps.CRUD.Get(ctx, trainingtypes.EntityTrainingEnrollment, "e1")
	if conv.AsString(row["status"]) != "completed" || conv.AsString(row["completed_at"]) != "2026-09-01" {
		t.Fatalf("row = %v", row)
	}
}

func TestApplyExternalProgressKeepsTheStartWhenCompletionArrivesTogether(t *testing.T) {
	svc, ctx := externalProgressService(t, enrolment("assigned", "2026-09-01"))
	outcome, err := svc.ApplyExternalProgress(ctx, "e1", ExternalProgress{StartedAt: day("2026-09-10"), CompletedAt: day("2026-09-20")})
	if err != nil || outcome != ExternalProgressCompleted {
		t.Fatalf("outcome = %q, %v", outcome, err)
	}
	row, _ := svc.deps.CRUD.Get(ctx, trainingtypes.EntityTrainingEnrollment, "e1")
	if row["started_at"] != "2026-09-10" || row["completed_at"] != "2026-09-20" {
		t.Fatalf("row = %v", row)
	}
}

func TestCompleteEnrollmentRejectsTomorrowInTheCompany(t *testing.T) {
	svc, ctx := externalProgressService(t, enrolment("assigned", "2026-09-01"))
	if _, err := svc.CompleteEnrollment(ctx, map[string]any{"id": "e1", "completed_at": "2026-09-26"}); err == nil {
		t.Fatal("tomorrow was accepted as an actual training completion")
	}
}

func TestApplyExternalProgressLeavesFinishedAndFutureEnrolmentsAlone(t *testing.T) {
	for name, row := range map[string]map[string]any{
		"completed": enrolment("completed", "2026-09-01"),
		"cancelled": enrolment("cancelled", "2026-09-01"),
		"future":    enrolment("assigned", "2026-10-01"),
	} {
		t.Run(name, func(t *testing.T) {
			svc, ctx := externalProgressService(t, row)
			outcome, err := svc.ApplyExternalProgress(ctx, "e1", ExternalProgress{StartedAt: day("2026-09-20"), CompletedAt: day("2026-09-21")})
			if err != nil || outcome != ExternalProgressUnchanged {
				t.Fatalf("outcome = %q, %v", outcome, err)
			}
		})
	}
}
