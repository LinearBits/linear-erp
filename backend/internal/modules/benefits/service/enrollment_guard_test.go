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

func TestEnrollmentNamesTheEmployeeAndThePlan(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"})
	repo.Seed("BenefitPlan", map[string]any{
		"id": "health", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"employee_cost": 10.0, "employer_cost": 20.0,
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	data := map[string]any{
		"employee_id": "e1", "benefit_plan_id": "health", "enrollment_date": "2026-01-01",
		"status": "terminated", "end_date": "2026-02-01", "termination_reason": "left",
	}
	if err := svc.NormalizeEnrollmentCreate(ctx, data); err != nil {
		t.Fatal(err)
	}
	if data["status"] != "active" || data["employee_id"] != "e1" || data["benefit_plan_id"] != "health" {
		t.Fatalf("enrollment = %v", data)
	}
	if _, ok := data["end_date"]; ok {
		t.Fatal("a new enrollment cannot set an end date")
	}
	if _, ok := data["termination_reason"]; ok {
		t.Fatal("a new enrollment cannot set a termination reason")
	}

	repo.Seed("BenefitEnrollment", map[string]any{
		"id": "en", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1",
		"benefit_plan_id": "health", "status": "active", "enrollment_date": "2026-01-01",
	})
	patch := map[string]any{"status": "terminated", "end_date": "2026-06-01", "coverage_level": "family"}
	if err := svc.NormalizeEnrollmentUpdate(ctx, "en", patch); err != nil {
		t.Fatal(err)
	}
	if _, ok := patch["status"]; ok {
		t.Fatal("a save must not end coverage")
	}
	if _, ok := patch["end_date"]; ok {
		t.Fatal("a save must not set an end date")
	}
	if patch["coverage_level"] != "family" {
		t.Fatalf("coverage = %#v", patch["coverage_level"])
	}
}

// An employee who left the company, by termination or resignation, is not
// enrolled in a plan.
func TestEnrollmentRefusesAnEmployeeWhoLeft(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("BenefitPlan", map[string]any{"id": "health", "tenant_id": "t1", "company_id": "c1", "status": "active"})
	for _, status := range []string{"active", "on_leave", "terminated", "resigned"} {
		repo.Seed("Employee", map[string]any{"id": status, "tenant_id": "t1", "company_id": "c1", "employment_status": status})
	}
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for status, employed := range map[string]bool{"active": true, "on_leave": true, "terminated": false, "resigned": false} {
		err := svc.NormalizeEnrollmentCreate(ctx, map[string]any{
			"employee_id": status, "benefit_plan_id": "health", "enrollment_date": "2026-01-01",
		})
		if (err == nil) != employed {
			t.Errorf("%s employee: err = %v, want enrolled=%v", status, err, employed)
		}
	}
}

// A cost cleared on an edit falls back to the plan's cost, as it does when
// the employee enrols; a cost the edit names is kept.
func TestEnrollmentEditClearedCostTakesThePlans(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("BenefitPlan", map[string]any{
		"id": "health", "tenant_id": "t1", "company_id": "c1", "status": "active",
		"employee_cost": 12.5, "employer_cost": 40.0,
	})
	repo.Seed("BenefitEnrollment", map[string]any{
		"id": "en", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "benefit_plan_id": "health",
		"status": "active", "enrollment_date": "2026-01-01", "employee_cost": 5.0, "employer_cost": 9.0,
	})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	patch := map[string]any{"employee_cost": "", "employer_cost": 30}
	if err := svc.NormalizeEnrollmentUpdate(ctx, "en", patch); err != nil {
		t.Fatal(err)
	}
	if patch["employee_cost"] != 12.5 || patch["employer_cost"] != 30.0 {
		t.Fatalf("costs = %#v / %#v, want the plan's 12.5 and the named 30", patch["employee_cost"], patch["employer_cost"])
	}
	untouched := map[string]any{"coverage_level": "family"}
	if err := svc.NormalizeEnrollmentUpdate(ctx, "en", untouched); err != nil {
		t.Fatal(err)
	}
	if _, ok := untouched["employee_cost"]; ok {
		t.Fatal("an edit that names no cost must not change it")
	}
}
