package service

import (
	"testing"
	"testing/synctest"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An employee sees their own issued payslips of the year with their lines;
// drafts, other years and colleagues' payslips are not among them.
func TestGetMyPayslips(t *testing.T) {
	repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
	repo.ListFilterFunc = equalityListFilter
	slip := func(id, employee, status, end string, gross, tax, net float64) {
		repo.Seed("Payslip", map[string]any{
			"id": id, "tenant_id": "tenant-test", "company_id": "company-test", "employee_id": employee, "employee_name": employee,
			"payroll_run_id": "run-" + id, "period_start": end[:8] + "01", "period_end": end, "status": status,
			"gross_pay": gross, "taxable_pay": gross, "tax_amount": tax, "total_deductions": gross - tax - net, "net_pay": net,
		})
	}
	slip("jun", "e1", "paid", "2026-06-30", 4000, 362.5, 3637.5)
	slip("jul", "e1", "finalized", "2026-07-31", 4000, 362.5, 3437.5)
	slip("aug", "e1", "draft", "2026-08-31", 4000, 362.5, 3637.5)
	slip("old", "e1", "paid", "2025-12-31", 4000, 362.5, 3637.5)
	slip("peer", "e2", "paid", "2026-06-30", 9000, 1000, 8000)
	repo.Seed("PayslipLine", map[string]any{"id": "l2", "tenant_id": "tenant-test", "company_id": "company-test", "payslip_id": "jul", "line_type": "tax", "name": "Income tax", "amount": 362.5, "sort_order": 1})
	repo.Seed("PayslipLine", map[string]any{"id": "l1", "tenant_id": "tenant-test", "company_id": "company-test", "payslip_id": "jul", "line_type": "base", "name": "Base pay", "amount": 4000.0, "is_taxable": true, "sort_order": 0})

	svc := newReadTestService(repo)
	ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "staff")
	got, err := svc.GetMyPayslips(ctx, types.MyPayslipsRequest{Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Payslips) != 2 || got.Payslips[0].ID != "jul" || got.Payslips[1].ID != "jun" {
		t.Fatalf("payslips = %+v, want July then June", got.Payslips)
	}
	if l := got.Payslips[0].Lines; len(l) != 2 || l[0].Type != "base" || l[1].Type != "tax" {
		t.Fatalf("July lines = %+v, want base then tax", l)
	}
	if got.YearToDate.Gross != 8000 || got.YearToDate.Tax != 725 || got.YearToDate.Net != 7075 {
		t.Fatalf("year to date = %+v", got.YearToDate)
	}

	summary, err := svc.GetPayrollYearSummary(testutil.AdminContext(t), types.PayrollYearSummaryRequest{Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Employees) != 2 || summary.Totals.Gross != 17000 || summary.Employees[0].EmployeeID != "e1" || summary.Employees[0].Payslips != 2 {
		t.Fatalf("year summary = %+v", summary)
	}
}

// With no year asked for, it is the year of the company's day, not of UTC's.
func TestGetMyPayslipsDefaultYearIsTheCompanys(t *testing.T) {
	for _, tc := range []struct {
		timezone string
		now      time.Time
		want     int
	}{
		{"Pacific/Kiritimati", time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), 2027},
		{"America/Los_Angeles", time.Date(2027, 1, 1, 5, 0, 0, 0, time.UTC), 2026},
	} {
		t.Run(tc.timezone, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				time.Sleep(time.Until(tc.now))
				repo := leaveFixture(t, "pending", day(2030, 3, 3), day(2030, 3, 5))
				repo.ListFilterFunc = equalityListFilter
				repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "EGP", "timezone": tc.timezone})
				ctx := testutil.ScopedContext(t, "tenant-test", "company-test", "staff-user", "staff")
				got, err := newReadTestService(repo).GetMyPayslips(ctx, types.MyPayslipsRequest{})
				if err != nil {
					t.Fatal(err)
				}
				if got.Year != tc.want {
					t.Fatalf("year = %d, want %d", got.Year, tc.want)
				}
			})
		})
	}
}
