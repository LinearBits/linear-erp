package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Tax is withheld cumulatively: June withholds the tax due on January–June
// pay less what January–May withheld, not June's pay annualized.
func TestBuildPayrollPreviews_CumulativeYearToDateTax(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{
		{"id": "raise", "salary": 8000.0, "employment_status": "active"},
		{"id": "cut", "salary": 1000.0, "employment_status": "active"},
		{"id": "new", "salary": 4000.0, "employment_status": "active", "hire_date": "2026-06-01"},
	}
	in := payrollInputs{decimals: 2,
		taxBrackets: testBrackets,
		ytd: map[string]yearToDate{
			// January–May at 4,000 a month, 362.50 withheld each month.
			"raise": {taxable: 20000, tax: 1812.5, from: day(2026, 1, 1)},
			"cut":   {taxable: 20000, tax: 1812.5, from: day(2026, 1, 1)},
		},
	}
	previews, skipped := mustPreviews(t, emps, nil, in, period)
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v", skipped)
	}
	tax := map[string]float64{}
	for _, p := range previews {
		tax[p.EmployeeID] = p.Tax
		if p.TaxablePay != p.Gross {
			t.Fatalf("%s: taxable pay %v, want its gross %v", p.EmployeeID, p.TaxablePay, p.Gross)
		}
	}
	// 28,000 over half a year is 56,000 a year: 0 + 1,500 + 2,250 + 2,200 =
	// 5,950, half of it 2,975, less 1,812.50 withheld.
	if tax["raise"] != 1162.5 {
		t.Fatalf("raise tax = %v, want 1,162.50", tax["raise"])
	}
	// 21,000 over half a year owes 1,050 less 1,812.50 withheld: nothing now.
	if tax["cut"] != 0 {
		t.Fatalf("cut tax = %v, want 0 (no mid-year refund)", tax["cut"])
	}
	// A June hire's tax year here starts in June: 4,000 a month.
	if tax["new"] != 362.5 {
		t.Fatalf("new hire tax = %v, want 362.50", tax["new"])
	}
}

// An employer contribution costs the employer on top of gross and never
// changes the employee's pay.
func TestBuildPayrollPreviews_EmployerContributions(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active"}}
	comps := []map[string]any{
		{"id": "si-employee", "name": "Social insurance", "component_type": "deduction", "calculation_type": "percentage", "rate": 11.0, "is_active": true, "applies_to": "all"},
		{"id": "si-employer", "name": "Social insurance (employer)", "component_type": "employer_contribution", "calculation_type": "percentage", "rate": 18.75, "is_active": true, "applies_to": "all"},
	}
	previews, _ := mustPreviews(t, emps, comps, payrollInputs{decimals: 2}, period)
	if len(previews) != 1 {
		t.Fatalf("previews = %v", previews)
	}
	p := previews[0]
	if p.EmployerContributions != 750 || p.Deductions != 440 || p.Gross != 4000 || p.Net != 3560 {
		t.Fatalf("payslip = %+v, want 750 employer contributions, 440 deducted, net 3,560", p)
	}
	var found bool
	for _, l := range p.Lines {
		if l.Type == "employer_contribution" && l.Amount == 750 && l.ComponentID == "si-employer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("lines = %+v, want the employer contribution line", p.Lines)
	}
}

// An employee this system has not paid yet this year is taxed on this
// period's pay annualized over the period alone: the months before it were
// not paid here, which is not the same as unpaid, so spreading this pay over
// them would under-withhold.
func TestBuildPayrollPreviews_FirstPayslipOfTheYearIsNotSpreadOverUnpaidMonths(t *testing.T) {
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	emps := []map[string]any{
		{"id": "veteran", "salary": 4000.0, "employment_status": "active", "hire_date": "2020-01-01"},
		{"id": "paid", "salary": 4000.0, "employment_status": "active", "hire_date": "2020-01-01"},
	}
	in := payrollInputs{decimals: 2, taxBrackets: testBrackets, ytd: map[string]yearToDate{
		// Paid here from April: April and May at 4,000, 362.50 withheld each.
		"paid": {taxable: 8000, tax: 725, from: day(2026, 4, 1)},
	}}
	previews, _ := mustPreviews(t, emps, nil, in, period)
	tax := map[string]float64{}
	for _, p := range previews {
		tax[p.EmployeeID] = p.Tax
	}
	if tax["veteran"] != 362.5 || tax["paid"] != 362.5 {
		t.Fatalf("tax = %v, want 362.50 each (4,000 a month either way)", tax)
	}
}

// Hired again in the same tax year, somebody owes the year's tax on the year's
// pay: the months before they left are not squeezed into the ones since.
func TestBuildPayrollPreviews_ARehireIsTaxedOnTheYearSinceTheirFirstPay(t *testing.T) {
	slip := func(id, start, end string, through any) map[string]any {
		return map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "employee_id": "again", "payroll_run_id": "run-" + id, "status": "paid",
			"period_start": start, "period_end": end, "salary_paid_through": through, "base_salary": 5000.0, "taxable_pay": 5000.0, "tax_amount": 0.0, "one_off_taxable": 0.0, "is_hourly": false}
	}
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Payslip", slip("may", "2026-05-01", "2026-05-31", nil), slip("june", "2026-06-01", "2026-06-30", "2026-06-10"))
	for _, tc := range []struct{ hired, start, end string }{{"2026-06-21", "2026-06-01", "2026-06-30"}, {"2026-09-01", "2026-09-01", "2026-09-30"}} {
		period := mustPeriod(t, tc.start, tc.end)
		ytd, err := payrollYearToDate(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "this", period, 2)
		if err != nil {
			t.Fatal(err)
		}
		from := newYearTax(map[string]any{"id": "again", "hire_date": tc.hired}, payrollInputs{ytd: ytd}, period, true)
		if want := yearMonths(day(2026, 5, 1), period.end) / 12; from.share != want {
			t.Errorf("hired again on %s: %v of the year, want %v (since May)", tc.hired, from.share, want)
		}
	}
	// Their first payslip is for a period they were hired in: the year starts there.
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	ytd, err := payrollYearToDate(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "this", period, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := newYearTax(map[string]any{"id": "again", "hire_date": "2026-05-16"}, payrollInputs{ytd: ytd}, period, true).share, yearMonths(day(2026, 5, 16), period.end)/12; got != want {
		t.Errorf("hired inside the first period: %v of the year, want %v", got, want)
	}
}
