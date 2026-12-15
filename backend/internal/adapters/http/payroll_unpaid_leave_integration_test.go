//go:build integration

package http_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPayrollRunUnpaidLeaveAndCompanyBrackets runs the payroll calculation
// against the real schema: approved unpaid leave (two requests and a
// weekend-only one) is deducted per company working day, and tax comes
// from the company's own bracket rows.
func TestPayrollRunUnpaidLeaveAndCompanyBrackets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID = "7a1c0e52-5d0b-4c71-9c55-0f6f3b2a1001"
		empID     = "7a1c0e52-5d0b-4c71-9c55-0f6f3b2a1003"
		typeID    = "7a1c0e52-5d0b-4c71-9c55-0f6f3b2a1004"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Unpaid Leave Payroll Co")
	cleanup := func() {
		c := context.Background()
		for _, q := range []string{
			`DELETE FROM payslips WHERE company_id = $1`,
			`DELETE FROM payroll_runs WHERE company_id = $1`,
			`DELETE FROM leave_requests WHERE company_id = $1`,
			`DELETE FROM leave_types WHERE company_id = $1`,
			`DELETE FROM employees WHERE company_id = $1`,
		} {
			_, _ = db.Exec(c, q, companyID)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`UPDATE companies SET settings = COALESCE(settings, '{}'::jsonb) || '{"weekend_days":["friday","saturday"]}'::jsonb WHERE id = $1`, companyID)
	// The company's own table: the first band taxed at 5% instead of the
	// built-in 0%.
	testutil.SeedPayrollTaxBrackets(ctx, t, db, tenantID, companyID,
		[2]float64{15000, 5}, [2]float64{30000, 10}, [2]float64{45000, 15}, [2]float64{60000, 20}, [2]float64{0, 25})
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, salary, salary_type)
		VALUES ($1, $2, $3, 'Unpaid Leave Employee', 'active', 4400, 'monthly')`, empID, tenantID, companyID)
	mustExec(`INSERT INTO leave_types (id, tenant_id, company_id, name, is_paid) VALUES ($1, $2, $3, 'Unpaid', false)`, typeID, tenantID, companyID)
	for i, r := range [][2]string{
		{"2026-06-02", "2026-06-03"}, // Tue-Wed
		{"2026-06-04", "2026-06-04"}, // Thu
		{"2026-06-05", "2026-06-06"}, // Fri-Sat: weekend
	} {
		mustExec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status)
			VALUES ($1, $2, $3, $4, $5, $6::date, $7::date, 'approved')`,
			fmt.Sprintf("7a1c0e52-5d0b-4c71-9c55-0f6f3b2a11%02d", i), tenantID, companyID, empID, typeID, r[0], r[1])
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db), EventBus: events.NewBus()})
	if cal, ok := hrservice.NewService(deps).(plugincaps.HRCalendarPort); ok {
		deps.Registry.Register(plugincaps.CapHRCalendar, cal)
	}
	svc := payrollservice.New(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-payroll-user", Role: "tenant_admin"})
	res, err := svc.ProcessPayroll(scoped, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30", RunNumber: "PR-UNPAID-1"})
	if err != nil {
		t.Fatal(err)
	}
	runID := res.PayrollRunID

	var status, notes string
	if err := db.QueryRow(ctx, `SELECT status, COALESCE(notes, '') FROM payroll_runs WHERE id = $1`, runID).Scan(&status, &notes); err != nil {
		t.Fatal(err)
	}
	if status != "calculated" {
		t.Fatalf("run status = %q (notes %q), want calculated", status, notes)
	}
	var base, days, deduction, gross, tax, net, totalDeductions float64
	err = db.QueryRow(ctx, `
		SELECT base_salary, unpaid_leave_days, unpaid_leave_deduction, gross_pay, tax_amount, net_pay, total_deductions
		FROM payslips WHERE payroll_run_id = $1 AND employee_id = $2`, runID, empID).
		Scan(&base, &days, &deduction, &gross, &tax, &net, &totalDeductions)
	if err != nil {
		t.Fatal(err)
	}
	// June 2026 has 22 Sun-Thu working days: 4,400 / 22 = 200 a day; 2, 3
	// and 4 June are unpaid.
	if base != 4400 || days != 3 || deduction != 600 || gross != 3800 {
		t.Fatalf("payslip base=%v days=%v deduction=%v gross=%v, want 4400/3/600/3800", base, days, deduction, gross)
	}
	// Annualized 45,600 through the company table: 15,000*5% + 15,000*10% +
	// 15,000*15% + 600*20% = 4,620 a year, 385 a month.
	if tax != 385 || net != 3415 || totalDeductions != 0 {
		t.Fatalf("payslip tax=%v net=%v deductions=%v, want 385/3415/0", tax, net, totalDeductions)
	}
	if gross-totalDeductions-tax != net {
		t.Fatalf("payslip does not balance: gross %v - deductions %v - tax %v != net %v", gross, totalDeductions, tax, net)
	}
}
