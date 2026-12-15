package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBuildPayrollPreviews_PerEmployeeSalaryComponents(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{
		{"id": "a", "salary": 3000.0, "employment_status": "active"},
		{"id": "b", "salary": 3000.0, "employment_status": "active"},
		{"id": "c", "salary": 3000.0, "employment_status": "active"},
	}
	comps := []map[string]any{
		// Everyone: transport 100.
		{"id": "transport", "component_type": "earning", "calculation_type": "fixed", "amount": 100.0, "is_active": true, "applies_to": "all"},
		// Only assigned staff: car allowance 500 (b gets its own 800).
		{"id": "car", "component_type": "earning", "calculation_type": "fixed", "amount": 500.0, "is_active": true, "applies_to": "selected"},
		// Everyone: pension 5% (c pays 10%).
		{"id": "pension", "component_type": "deduction", "calculation_type": "percentage", "rate": 5.0, "is_active": true, "applies_to": "all"},
	}
	in := flatTax(0)
	in.salaryAssignments = map[string]map[string]map[string]any{
		"a": {"car": {"salary_component_id": "car", "employee_id": "a"}},
		"b": {"car": {"salary_component_id": "car", "employee_id": "b", "amount": 800.0}},
		"c": {"pension": {"salary_component_id": "pension", "employee_id": "c", "rate": 10.0}},
	}
	previews, _ := mustPreviews(t, emps, comps, in, period)
	got := map[string][2]float64{}
	for _, p := range previews {
		got[p.EmployeeID] = [2]float64{p.Earnings, p.Deductions}
	}
	want := map[string][2]float64{"a": {600, 150}, "b": {900, 150}, "c": {100, 300}}
	for id, w := range want {
		if got[id] != w {
			t.Fatalf("%s earnings/deductions = %v, want %v (all %v)", id, got[id], w, got)
		}
	}
}

func TestPayrollSalaryAssignments_CompanyScoped(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("EmployeeSalaryComponent",
		map[string]any{"id": "x1", "tenant_id": "t1", "company_id": "c1", "employee_id": "e1", "salary_component_id": "car", "amount": 700.0},
		map[string]any{"id": "x2", "tenant_id": "t1", "company_id": "c2", "employee_id": "e9", "salary_component_id": "car"},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})
	got, err := payrollSalaryAssignments(ctx, crud.NewCRUDPort(repo), "t1", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["e1"]["car"]["amount"] != 700.0 {
		t.Fatalf("assignments = %v", got)
	}
}
