package service

import (
	"context"
	"strings"
	"testing"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPayrollYearToDateDoesNotTreatDraftTaxAsWithheld(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Payslip", map[string]any{
		"id": "draft", "employee_id": "e1", "tenant_id": "t1", "company_id": "c1",
		"payroll_run_id": "prior", "period_start": "2026-01-01", "period_end": "2026-01-31",
		"status": "draft", "taxable_pay": 10000.0, "tax_amount": 1000.0,
	})
	ytd, err := payrollYearToDate(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "current", mustPeriod(t, "2026-02-01", "2026-02-28"), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(ytd) != 0 {
		t.Errorf("unapproved draft changed later withholding: %+v", ytd)
	}
	previews, _ := mustPreviews(t, []map[string]any{{"id": "e1", "salary": 1000.0, "employment_status": "active"}}, nil,
		payrollInputs{decimals: 2, taxBrackets: testBrackets, ytd: ytd}, mustPeriod(t, "2026-02-01", "2026-02-28"))
	if len(previews) != 1 || previews[0].Tax != 0 {
		t.Fatalf("draft history changed the tax-free employee's withholding: %+v", previews)
	}
}

func TestPayrollYearToDateKeepsApprovedAndPaidTax(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	for _, status := range []string{"finalized", "paid"} {
		repo.Seed("Payslip", map[string]any{
			"id": status, "employee_id": "e1", "tenant_id": "t1", "company_id": "c1",
			"payroll_run_id": "prior", "period_start": "2026-01-01", "period_end": "2026-01-31",
			"status": status, "taxable_pay": 1000.0, "tax_amount": 100.0,
		})
	}
	ytd, err := payrollYearToDate(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "current", mustPeriod(t, "2026-02-01", "2026-02-28"), 2)
	if err != nil || ytd["e1"].taxable != 2000 || ytd["e1"].tax != 200 {
		t.Fatalf("approved withholding omitted: %+v, %v", ytd, err)
	}
}

func TestPayrollCannotCalculateAfterUnapprovedPeriod(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	seedTaxBrackets(repo, "t1", "c1", flatTax(10).taxBrackets)
	repo.Seed("Employee", map[string]any{"id": "e1", "tenant_id": "t1", "company_id": "c1", "salary": 1000.0, "employment_status": "active"})
	repo.Seed("PayrollRun", map[string]any{"id": "prior", "tenant_id": "t1", "company_id": "c1", "run_number": "PR-JAN", "period_start": "2026-01-01", "period_end": "2026-01-31", "status": runCalculated})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc := newCalcTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), TxMgr: testTxManager{}, Outbox: &payrollTestOutbox{}}))
	result, err := svc.ProcessPayroll(ctx, types.ProcessPayrollRequest{CompanyID: "c1", PeriodStart: "2026-02-01", PeriodEnd: "2026-02-28"})
	if err == nil || !strings.Contains(err.Error(), "earlier") {
		t.Fatalf("later period calculated while prior withholding is unapproved: result=%+v error=%v", result, err)
	}
}

func TestPayrollCannotRemoveInputsConsumedByLaterPeriod(t *testing.T) {
	for _, action := range []string{"cancel", "reverse"} {
		t.Run(action, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			status := runCalculated
			if action == "reverse" {
				status = runApproved
			}
			repo.Seed("PayrollRun", map[string]any{"id": "prior", "tenant_id": "t1", "company_id": "c1", "run_number": "PR-JAN", "period_start": "2026-01-01", "period_end": "2026-01-31", "status": status})
			repo.Seed("PayrollRun", map[string]any{"id": "later", "tenant_id": "t1", "company_id": "c1", "run_number": "PR-FEB", "period_start": "2026-02-01", "period_end": "2026-02-28", "status": runCalculated})
			p := &payrollRunPort{crud: crud.NewCRUDPort(repo), txMgr: testTxManager{}, outbox: &payrollTestOutbox{}}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
			var err error
			if action == "cancel" {
				_, err = p.CancelPayrollRun(ctx, types.CancelPayrollRunRequest{PayrollRunID: "prior"})
			} else {
				_, err = p.ReversePayrollRun(ctx, types.ReversePayrollRunRequest{PayrollRunID: "prior", Reason: "Correct salary", ReversalDate: "2026-02-28"})
			}
			if err == nil || !strings.Contains(err.Error(), "later") {
				t.Fatalf("%s invalidated later payroll inputs: %v", action, err)
			}
			run, _ := repo.Get(ctx, "PayrollRun", "prior")
			if run["status"] != status {
				t.Fatalf("prior run mutated despite dependent later period: %v", run["status"])
			}
		})
	}
}

// Money back for expenses, paid in an off-cycle run before the first salary,
// is not taxed and does not make its month one the employee was paid for: that
// would spread the salary over it and withhold too little tax.
func TestPayrollYearToDateSkipsTheDaysOfUntaxedPayItems(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = equalityListFilter
	repo.Seed("Payslip", map[string]any{
		"id": "expenses", "employee_id": "e1", "tenant_id": "t1", "company_id": "c1", "payroll_run_id": "off-cycle",
		"period_start": "2026-01-01", "period_end": "2026-01-31", "status": "paid",
		"base_salary": 0.0, "gross_pay": 200.0, "taxable_pay": 0.0, "one_off_taxable": 0.0, "tax_amount": 0.0,
	})
	period := mustPeriod(t, "2026-06-01", "2026-06-30")
	ytd, err := payrollYearToDate(context.Background(), crud.NewCRUDPort(repo), "t1", "c1", "current", period, 2)
	if err != nil {
		t.Fatal(err)
	}
	previews, _ := mustPreviews(t, []map[string]any{{"id": "e1", "salary": 4000.0, "employment_status": "active", "hire_date": "2020-01-01"}}, nil,
		payrollInputs{decimals: 2, taxBrackets: testBrackets, ytd: ytd}, period)
	if len(previews) != 1 || previews[0].Tax != 362.5 {
		t.Fatalf("payslips %+v, want 362.50 of tax on the first salary of the year", previews)
	}
}
