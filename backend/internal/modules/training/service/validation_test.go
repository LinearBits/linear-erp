package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestNormalizeCourseFields(t *testing.T) {
	data := map[string]any{"course_code": " C1 ", "name": " Fire safety ", "course_type": "SAFETY", "duration_hours": "2.345", "renewal_months": 12.0, "owner_employee_id": " "}
	if err := normalizeCourseFields(data, false); err != nil {
		t.Fatal(err)
	}
	if data["course_code"] != "C1" || data["name"] != "Fire safety" || data["course_type"] != "safety" ||
		data["duration_hours"] != 2.35 || data["renewal_months"] != 12 || data["owner_employee_id"] != nil {
		t.Fatalf("normalized: %#v", data)
	}
	for name, bad := range map[string]map[string]any{
		"missing code":    {"name": "N"},
		"unknown type":    {"course_code": "C", "name": "N", "course_type": "cooking"},
		"zero hours":      {"course_code": "C", "name": "N", "duration_hours": 0},
		"rounds to zero":  {"course_code": "C", "name": "N", "duration_hours": 0.004},
		"fraction months": {"course_code": "C", "name": "N", "renewal_months": 2.5},
		"huge renewal":    {"course_code": "C", "name": "N", "renewal_months": 500},
	} {
		if err := normalizeCourseFields(bad, false); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	clear := map[string]any{"duration_hours": "", "renewal_months": nil}
	if err := normalizeCourseFields(clear, true); err != nil || clear["duration_hours"] != nil || clear["renewal_months"] != nil {
		t.Fatalf("blank values clear optional fields: %#v %v", clear, err)
	}
}

func TestNormalizeEnrollmentDates(t *testing.T) {
	data := map[string]any{"enrolled_at": "2026-01-10T00:00:00Z", "due_date": "2026-02-01"}
	if err := normalizeEnrollmentDates(data, nil); err != nil || data["enrolled_at"] != "2026-01-10" {
		t.Fatalf("dates: %#v %v", data, err)
	}
	if err := normalizeEnrollmentDates(map[string]any{"enrolled_at": "2026-01-10", "due_date": "2026-01-09"}, nil); err == nil {
		t.Fatal("due before enrollment must fail")
	}
	if err := normalizeEnrollmentDates(map[string]any{}, nil); err == nil {
		t.Fatal("enrolled_at is required on create")
	}
	stored := map[string]any{"enrolled_at": "2026-01-10", "due_date": "2026-02-01"}
	if err := normalizeEnrollmentDates(map[string]any{"due_date": "2026-01-01"}, stored); err == nil {
		t.Fatal("update: due before the stored enrollment date must fail")
	}
	if err := normalizeEnrollmentDates(map[string]any{"enrolled_at": "2026-03-01"}, stored); err == nil {
		t.Fatal("update: enrollment after the stored due date must fail")
	}
	started := map[string]any{"enrolled_at": "2026-01-10", "started_at": "2026-01-12"}
	if err := normalizeEnrollmentDates(map[string]any{"enrolled_at": "2026-01-13"}, started); err == nil {
		t.Fatal("update: enrollment after the training started must fail")
	}
	if err := normalizeEnrollmentDates(map[string]any{"enrolled_at": "2026-01-12"}, started); err != nil {
		t.Fatalf("update: enrollment on the start day is fine: %v", err)
	}
	if err := normalizeEnrollmentDates(map[string]any{"due_date": "2026-02-01"}, started); err != nil {
		t.Fatalf("update: due date alone is fine once started: %v", err)
	}
	patch := map[string]any{"due_date": ""}
	if err := normalizeEnrollmentDates(patch, stored); err != nil || patch["due_date"] != nil {
		t.Fatalf("clearing the due date: %#v %v", patch, err)
	}
}

func TestCourseUniquenessAndEnrollmentGuards(t *testing.T) {
	t.Parallel()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("TrainingCourse",
		map[string]any{"id": "c-arch", "tenant_id": "t1", "company_id": "c1", "course_code": "Fire-1", "status": "active", "archived": true},
		map[string]any{"id": "c-live", "tenant_id": "t1", "company_id": "c1", "course_code": "CPR-1", "status": "active"},
	)
	repo.Seed("Employee",
		map[string]any{"id": "e-act", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"},
		map[string]any{"id": "e-arch", "tenant_id": "t1", "company_id": "c1", "archived": true, "employment_status": "active"},
		map[string]any{"id": "e-term", "tenant_id": "t1", "company_id": "c1", "employment_status": "terminated"},
	)
	repo.Seed("TrainingEnrollment",
		map[string]any{"id": "en-arch", "tenant_id": "t1", "company_id": "c1", "employee_id": "e-act", "course_id": "c-live", "status": "assigned", "archived": true},
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	if err := requireUniqueCourseCode(ctx, svc.deps.CRUD, "FIRE-1", "new"); !apperr.IsConflict(err) {
		t.Fatalf("case-colliding archived course code = %v, want Conflict", err)
	}
	if err := requireUniqueCourseCode(ctx, svc.deps.CRUD, "FIRE-1", "c-arch"); err != nil {
		t.Fatalf("self course code update = %v, want nil", err)
	}
	for _, empID := range []string{"e-arch", "e-term"} {
		err := svc.NormalizeEnrollmentCreate(ctx, map[string]any{"employee_id": empID, "course_id": "c-live"})
		if !apperr.IsBadRequest(err) {
			t.Errorf("enroll %s: err = %v, want validation error", empID, err)
		}
	}
	if err := svc.NormalizeEnrollmentCreate(ctx, map[string]any{"employee_id": "e-act", "course_id": "c-live"}); !apperr.IsConflict(err) {
		t.Fatalf("duplicate open archived enrollment = %v, want Conflict", err)
	}
}
