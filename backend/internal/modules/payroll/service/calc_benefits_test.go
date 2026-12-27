package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBuildPayrollPreviews_BenefitDeductions(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{
		{"id": "pre", "salary": 4000.0, "employment_status": "active"},
		{"id": "post", "salary": 4000.0, "employment_status": "active"},
		{"id": "none", "salary": 4000.0, "employment_status": "active"},
		// Joined the plan on 16 June: half the month is charged.
		{"id": "half", "salary": 4000.0, "employment_status": "active"},
	}
	in := flatTax(10)
	in.benefits = map[string][]benefitCharge{
		"pre":  {{employee: 200, employer: 300, preTax: true, from: day(2026, 1, 1)}},
		"post": {{employee: 200, employer: 300, from: day(2026, 1, 1)}},
		"half": {{employee: 200, employer: 300, from: day(2026, 6, 16)}},
	}
	previews, skipped := mustPreviews(t, emps, nil, in, period)
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v", skipped)
	}
	got := map[string]struct{ tax, ded, net, pre, post, employer float64 }{}
	for _, p := range previews {
		if p.Net != p.Gross-p.Deductions-p.Tax {
			t.Fatalf("%s: net invariant broken: %+v", p.EmployeeID, p)
		}
		got[p.EmployeeID] = struct{ tax, ded, net, pre, post, employer float64 }{p.Tax, p.Deductions, p.Net, p.BenefitPreTax, p.BenefitPostTax, p.EmployerBenefit}
	}
	// Pre-tax: 10% tax on 3,800; post-tax: 10% tax on 4,000.
	if g := got["pre"]; g.pre != 200 || g.post != 0 || g.tax != 380 || g.ded != 200 || g.net != 3420 || g.employer != 300 {
		t.Fatalf("pre-tax = %+v", g)
	}
	if g := got["post"]; g.post != 200 || g.pre != 0 || g.tax != 400 || g.ded != 200 || g.net != 3400 || g.employer != 300 {
		t.Fatalf("post-tax = %+v", g)
	}
	if g := got["none"]; g.ded != 0 || g.employer != 0 || g.net != 3600 {
		t.Fatalf("no benefits = %+v", g)
	}
	if g := got["half"]; g.post != 100 || g.employer != 150 {
		t.Fatalf("half-month enrollment = %+v", g)
	}
}

func TestPayrollBenefits_LoadsEnrolmentsCoveringThePeriod(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	seed := func(entity string, row map[string]any) {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		repo.Seed(entity, row)
	}
	seed("BenefitPlan", map[string]any{"id": "health", "pre_tax": true})
	seed("BenefitPlan", map[string]any{"id": "gym", "pre_tax": false})
	seed("BenefitEnrollment", map[string]any{"id": "a", "employee_id": "e1", "benefit_plan_id": "health", "status": "active", "enrollment_date": "2026-01-01", "employee_cost": 100.0, "employer_cost": 250.0})
	seed("BenefitEnrollment", map[string]any{"id": "b", "employee_id": "e1", "benefit_plan_id": "gym", "status": "terminated", "enrollment_date": "2026-01-01", "end_date": "2026-06-10", "employee_cost": 30.0, "employer_cost": 0.0})
	seed("BenefitEnrollment", map[string]any{"id": "c", "employee_id": "e1", "benefit_plan_id": "gym", "status": "terminated", "enrollment_date": "2025-01-01", "end_date": "2026-05-31", "employee_cost": 30.0})
	seed("BenefitEnrollment", map[string]any{"id": "d", "employee_id": "e2", "benefit_plan_id": "gym", "status": "active", "enrollment_date": "2026-07-01", "employee_cost": 30.0})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	got, err := payrollBenefits(ctx, crud.NewCRUDPort(repo), "t1", "c1", period)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got["e1"]) != 2 {
		t.Fatalf("charges = %+v", got)
	}
	b := benefitsFor(map[string]any{"id": "e1"}, got["e1"], period, 2)
	// Health all month pre-tax; gym 1–10 June (10 of 30 days) post-tax.
	if b.preTax != 100 || b.postTax != 10 || b.employer != 250 {
		t.Fatalf("amounts = %+v", b)
	}
}

func TestHandlePayrollRunCreated_WritesBenefitLines(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "full_name": "Alice", "salary": 4000.0, "employment_status": "active"})
	repo.Seed("BenefitPlan", map[string]any{"id": "health", "tenant_id": "t1", "company_id": "c1", "pre_tax": true})
	repo.Seed("BenefitEnrollment", map[string]any{"id": "en", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "benefit_plan_id": "health", "status": "active", "enrollment_date": "2026-01-01", "employee_cost": 150.0, "employer_cost": 400.0})
	reg := newPayrollFunctions(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := dispatchPayroll(ctx, reg, map[string]any{"company_id": "c1", "period_start": "2026-06-01", "period_end": "2026-06-30"})
	if err != nil {
		t.Fatal(err)
	}
	slips, _, err := repo.List(ctx, "Payslip", map[string]any{"payroll_run_id": res.PayrollRunID}, 10, 0)
	if err != nil || len(slips) != 1 {
		t.Fatalf("payslips = %v (%v)", slips, err)
	}
	s := slips[0]
	if s["benefit_deduction_pre_tax"] != 150.0 || s["benefit_deduction_post_tax"] != 0.0 || s["employer_benefit_contribution"] != 400.0 {
		t.Fatalf("payslip benefit lines = %v", s)
	}
	run, _ := repo.Get(ctx, "PayrollRun", res.PayrollRunID)
	if run["total_employer_benefits"] != 400.0 {
		t.Fatalf("run employer benefits = %v", run["total_employer_benefits"])
	}
}
