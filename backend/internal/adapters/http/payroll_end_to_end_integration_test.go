//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/modules/payroll"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPayrollMonthEndToEnd runs June 2026 payroll for a small company on the
// real schema and the real finance posting: a salaried employee with an
// allowance, a pension deduction, a pre-tax medical plan and one day of
// unpaid leave; a mid-month hire; an hourly employee paid from an approved
// timesheet; and an employee who left on the 10th. It checks every payslip
// line, the four-eyes approval, the accrual journal and the payment journal.
func TestPayrollMonthEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Payroll E2E Tenant", "Payroll E2E Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{
			"payroll_remittances", "payroll_liabilities", "payroll_leave_days",
			"transaction_ledgers", "journals", "payslips", "payroll_runs", "timesheet_entries", "timesheets",
			"leave_requests", "leave_types", "benefit_enrollments", "benefit_plans", "salary_components",
			"company_holidays", "payroll_tax_brackets", "employees", "chart_of_accounts", "outbox_events", "audit_logs",
		} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	// Company tax table (annual): 0% to 12,000, 10% to 36,000, 20% above.
	mustExec(`DELETE FROM payroll_tax_brackets WHERE company_id = $1`, companyID)
	for i, b := range []struct {
		upTo any
		rate float64
	}{{12000, 0}, {36000, 10}, {nil, 20}} {
		mustExec(`INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, up_to, rate, sort_order) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			uuid.NewString(), tenantID, companyID, "Band", b.upTo, b.rate, i)
	}
	// Thursday 18 June is a company holiday: June has 21 working days.
	mustExec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date) VALUES ($1, $2, $3, 'Holiday', '2026-06-18')`,
		uuid.NewString(), tenantID, companyID)
	mustExec(`INSERT INTO salary_components (id, tenant_id, company_id, name, component_type, calculation_type, amount, rate, is_taxable)
		VALUES ($1, $2, $3, 'Transport', 'earning', 'fixed', 500, 0, true), ($4, $2, $3, 'Pension', 'deduction', 'percentage', 0, 5, false)`,
		uuid.NewString(), tenantID, companyID, uuid.NewString())

	salaried, hired, hourly, leaver := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, salary, salary_type, hourly_rate, hire_date, termination_date) VALUES
		($1, $5, $6, 'Salaried', 'active', 6000, 'monthly', NULL, '2025-01-01', NULL),
		($2, $5, $6, 'Mid-month hire', 'probation', 3000, 'monthly', NULL, '2026-06-16', NULL),
		($3, $5, $6, 'Hourly', 'active', NULL, 'hourly', 20, '2025-01-01', NULL),
		($4, $5, $6, 'Leaver', 'terminated', 3000, 'monthly', NULL, '2025-01-01', '2026-06-10')`,
		salaried, hired, hourly, leaver, tenantID, companyID)

	planID := uuid.NewString()
	mustExec(`INSERT INTO benefit_plans (id, tenant_id, company_id, name, plan_code, status, employee_cost, employer_cost, pre_tax, archived)
		VALUES ($1, $2, $3, 'Medical', 'MED', 'retired', 200, 300, true, true)`, planID, tenantID, companyID)
	mustExec(`INSERT INTO benefit_enrollments (id, tenant_id, company_id, employee_id, benefit_plan_id, enrollment_date, end_date, employee_cost, employer_cost, status, archived)
		VALUES ($1, $2, $3, $4, $5, '2026-01-01', '2026-06-30', 200, 300, 'terminated', true)`, uuid.NewString(), tenantID, companyID, salaried, planID)

	unpaidType := uuid.NewString()
	mustExec(`INSERT INTO leave_types (id, tenant_id, company_id, name, is_paid) VALUES ($1, $2, $3, 'Unpaid', false)`, unpaidType, tenantID, companyID)
	mustExec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status)
		VALUES ($1, $2, $3, $4, $5, '2026-06-02', '2026-06-02', 'approved')`, uuid.NewString(), tenantID, companyID, salaried, unpaidType)

	sheetID := uuid.NewString()
	mustExec(`INSERT INTO timesheets (id, tenant_id, company_id, employee_id, period_start, period_end, status)
		VALUES ($1, $2, $3, $4, '2026-06-01', '2026-06-30', 'approved')`, sheetID, tenantID, companyID, hourly)
	for _, day := range []string{"2026-06-03", "2026-06-04"} {
		mustExec(`INSERT INTO timesheet_entries (id, tenant_id, company_id, timesheet_id, work_date, hours, description)
			VALUES ($1, $2, $3, $4, $5, 8, 'Shop floor')`, uuid.NewString(), tenantID, companyID, sheetID, day)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	fin := financeservice.NewService(deps, finrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	if cal, ok := hrservice.NewService(deps).(plugincaps.HRCalendarPort); ok {
		deps.Registry.Register(plugincaps.CapHRCalendar, cal)
	}
	hr := payrollservice.New(deps)
	runs := payroll.NewPayrollRunPort(deps)

	as := func(user, role string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user, Role: role})
	}
	runner, approver := as("00000000-0000-4000-8000-000000000201", "manager"), as("00000000-0000-4000-8000-000000000202", "manager")
	if _, err := fin.SeedChartOfAccounts(runner, financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatalf("seed chart: %v", err)
	}

	started, err := hr.ProcessPayroll(runner, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30", PayDate: "2026-06-30"})
	if err != nil {
		t.Fatalf("processPayroll: %v", err)
	}
	if started.Status != "calculated" {
		var notes string
		_ = db.QueryRow(ctx, `SELECT COALESCE(notes, '') FROM payroll_runs WHERE id = $1`, started.PayrollRunID).Scan(&notes)
		t.Fatalf("run status = %q (notes %q), want calculated", started.Status, notes)
	}
	if _, err := hr.ProcessPayroll(runner, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-15", PeriodEnd: "2026-07-14"}); !apperr.IsConflict(err) {
		t.Fatalf("an overlapping run was started: %v", err)
	}

	type slip struct {
		base, unpaidDays, unpaid, earnings, deductions, preTax, employer, tax, gross, net float64
		status                                                                            string
	}
	want := map[string]slip{
		// 6,000 less 1/21 for the unpaid day (285.71); +500 allowance; 5%
		// pension on 5,714.29 plus 200 pre-tax medical; tax on 6,014.29 a
		// month (72,171.48 a year): 2,400 + 20% of 36,171.48 = 9,634.30 / 12.
		salaried: {6000, 1, 285.71, 500, 485.71, 200, 300, 802.86, 6214.29, 4925.72, "draft"},
		// Hired on the 16th: 15/30 of salary and allowance; tax as if
		// earning 1,750 for half a month (42,000 a year) = 3,600 / 12 / 2.
		hired: {1500, 0, 0, 250, 75, 0, 0, 150, 1750, 1525, "draft"},
		// 16 approved hours at 20 plus the allowance; under the 0% band.
		hourly: {320, 0, 0, 500, 16, 0, 0, 0, 820, 804, "draft"},
		// Left on the 10th: 10/30 of the month.
		leaver: {1000, 0, 0, 166.67, 50, 0, 0, 100, 1166.67, 1016.67, "draft"},
	}
	readSlips := func() map[string]slip {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT employee_id, base_salary, unpaid_leave_days, unpaid_leave_deduction, total_earnings,
			total_deductions, benefit_deduction_pre_tax, employer_benefit_contribution, tax_amount, gross_pay, net_pay, status
			FROM payslips WHERE payroll_run_id = $1`, started.PayrollRunID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]slip{}
		for rows.Next() {
			var id string
			var s slip
			if err := rows.Scan(&id, &s.base, &s.unpaidDays, &s.unpaid, &s.earnings, &s.deductions, &s.preTax, &s.employer, &s.tax, &s.gross, &s.net, &s.status); err != nil {
				t.Fatal(err)
			}
			got[id] = s
		}
		return got
	}
	got := readSlips()
	if len(got) != len(want) {
		t.Fatalf("payslips = %+v, want one for each of the 4 employees", got)
	}
	for id, w := range want {
		if got[id] != w {
			t.Fatalf("payslip %s = %+v, want %+v", id, got[id], w)
		}
	}

	// Each payslip is its lines: base less unpaid leave plus earnings is the
	// gross; deductions, benefits and tax are what comes off it.
	var badSlips int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM payslips p WHERE p.payroll_run_id = $1 AND (
		p.gross_pay <> (SELECT COALESCE(SUM(CASE l.line_type WHEN 'unpaid_leave' THEN -l.amount WHEN 'base' THEN l.amount WHEN 'earning' THEN l.amount ELSE 0 END), 0) FROM payslip_lines l WHERE l.payslip_id = p.id)
		OR p.total_deductions <> (SELECT COALESCE(SUM(l.amount), 0) FROM payslip_lines l WHERE l.payslip_id = p.id AND l.line_type IN ('deduction', 'benefit_pre_tax', 'benefit_post_tax'))
		OR p.tax_amount <> (SELECT COALESCE(SUM(l.amount), 0) FROM payslip_lines l WHERE l.payslip_id = p.id AND l.line_type = 'tax'))`,
		started.PayrollRunID).Scan(&badSlips); err != nil || badSlips != 0 {
		t.Fatalf("%d payslips disagree with their lines (%v)", badSlips, err)
	}

	// Four eyes: the user who ran payroll cannot approve it.
	if _, err := runs.ApprovePayrollRun(runner, payrolltypes.PayrollRunRequest{PayrollRunID: started.PayrollRunID}); !apperr.IsForbidden(err) {
		t.Fatalf("the payroll runner approved their own run: %v", err)
	}
	approved, err := runs.ApprovePayrollRun(approver, payrolltypes.PayrollRunRequest{PayrollRunID: started.PayrollRunID})
	if err != nil {
		t.Fatalf("approvePayrollRun: %v", err)
	}
	if approved.PayslipCount != 4 || approved.TotalNetPay != 8271.39 || approved.JournalEntryID == "" {
		t.Fatalf("approval = %+v", approved)
	}

	type line struct{ debit, credit float64 }
	// Postings are keyed by their dedupe key (payroll-run:<id>, payroll-payment:<id>).
	journalLines := func(key string) map[string]line {
		t.Helper()
		// Account codes carry the company's prefix (PAYR-6000).
		rows, err := db.Query(ctx, `SELECT regexp_replace(a.account_code, '^.*-', ''), sum(l.debit), sum(l.credit) FROM transaction_ledgers l
			JOIN journals j ON j.id = l.journal_id
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.company_id = $1 AND j.dedupe_key = $2
			GROUP BY 1`, companyID, key)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]line{}
		for rows.Next() {
			var code string
			var l line
			if err := rows.Scan(&code, &l.debit, &l.credit); err != nil {
				t.Fatal(err)
			}
			out[code] = l
		}
		return out
	}
	accrual := journalLines("payroll-run:" + started.PayrollRunID)
	wantAccrual := map[string]line{
		"6000": {9950.96, 0}, // gross pay
		"6010": {300, 0},     // employer medical share
		"2120": {0, 1052.86}, // income tax withheld
		"2130": {0, 426.71},  // pension withheld
		"2140": {0, 500},     // medical premiums owed: 200 employee + 300 employer
		"2110": {0, 8271.39}, // net pay owed
	}
	if len(accrual) != len(wantAccrual) {
		t.Fatalf("accrual journal = %+v, want %+v", accrual, wantAccrual)
	}
	for code, w := range wantAccrual {
		if accrual[code] != w {
			t.Fatalf("accrual %s = %+v, want %+v (journal %+v)", code, accrual[code], w, accrual)
		}
	}
	for _, s := range readSlips() {
		if s.status != "finalized" {
			t.Fatalf("payslip after approval = %+v", s)
		}
	}

	paid, err := runs.PayPayrollRun(approver, payrolltypes.PayPayrollRunRequest{PayrollRunID: started.PayrollRunID, PaymentDate: "2026-06-30"})
	if err != nil {
		t.Fatalf("payPayrollRun: %v", err)
	}
	if !paid.Paid || paid.TotalNetPay != 8271.39 {
		t.Fatalf("payment = %+v", paid)
	}
	payment := journalLines("payroll-payment:" + started.PayrollRunID)
	if len(payment) != 2 || payment["2110"] != (line{8271.39, 0}) || payment["1010"] != (line{0, 8271.39}) {
		t.Fatalf("payment journal = %+v, want Dr 2110 / Cr 1010 8,271.39", payment)
	}
	again, err := runs.PayPayrollRun(approver, payrolltypes.PayPayrollRunRequest{PayrollRunID: started.PayrollRunID})
	if err != nil || !again.AlreadyPaid {
		t.Fatalf("second payment = %+v, %v", again, err)
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM payroll_runs WHERE id = $1`, started.PayrollRunID).Scan(&status); err != nil || status != "paid" {
		t.Fatalf("run status = %q, %v", status, err)
	}
	for _, s := range readSlips() {
		if s.status != "paid" {
			t.Fatalf("payslip after payment = %+v", s)
		}
	}

	// What approval withheld is owed until remitted: the tax is paid over
	// from the bank with the authority's reference.
	owed := func() map[string]float64 {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT liability, outstanding::float8 FROM payroll_liabilities WHERE company_id = $1`, companyID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]float64{}
		for rows.Next() {
			var k string
			var v float64
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		return out
	}
	if o := owed(); o["income_tax"] != 1052.86 || o["deductions"] != 426.71 || o["benefits"] != 500 {
		t.Fatalf("liabilities = %v, want the accrual's tax, pension and medical", o)
	}
	remittanceID := uuid.NewString()
	remitted, err := runs.RemitPayrollLiability(approver, payrolltypes.RemitPayrollLiabilityRequest{
		RemittanceID: remittanceID, Liability: payrolltypes.LiabilityIncomeTax, Amount: 1052.86,
		PaymentAccountID: "1010", PaymentDate: "2026-07-10", Reference: "ETA 2026-06",
	})
	if err != nil || remitted.Outstanding != 0 {
		t.Fatalf("remit tax = %+v, %v", remitted, err)
	}
	if r := journalLines("payroll-remittance:" + remittanceID); len(r) != 2 || r["2120"] != (line{1052.86, 0}) || r["1010"] != (line{0, 1052.86}) {
		t.Fatalf("remittance journal = %+v, want Dr 2120 / Cr 1010 1,052.86", r)
	}
	if _, err := runs.RemitPayrollLiability(approver, payrolltypes.RemitPayrollLiabilityRequest{
		RemittanceID: uuid.NewString(), Liability: payrolltypes.LiabilityIncomeTax, Amount: 0.01,
		PaymentAccountID: "1010", PaymentDate: "2026-07-10", Reference: "twice",
	}); err == nil {
		t.Fatal("remitted more tax than is owed")
	}
}
