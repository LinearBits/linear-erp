//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPayrollHolidaysAndManualTimesheetEntries runs a payroll on the real
// schema: a company holiday is neither an unpaid-leave day nor a working day,
// and a manual timesheet entry replaces the attendance-created entry of its
// day in hourly pay.
func TestPayrollHolidaysAndManualTimesheetEntries(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2001"
		salaried  = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2003"
		hourly    = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2004"
		typeID    = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2005"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Holiday Payroll Co")
	cleanup := func() {
		c := context.Background()
		for _, q := range []string{
			`DELETE FROM payslips WHERE company_id = $1`,
			`DELETE FROM payroll_runs WHERE company_id = $1`,
			`DELETE FROM timesheet_entries WHERE company_id = $1`,
			`DELETE FROM timesheets WHERE company_id = $1`,
			`DELETE FROM company_holidays WHERE company_id = $1`,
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
	testutil.SeedPayrollTaxBrackets(ctx, t, db, tenantID, companyID, [2]float64{0, 0})
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, salary, salary_type)
		VALUES ($1, $2, $3, 'Salaried', 'active', 4200, 'monthly')`, salaried, tenantID, companyID)
	mustExec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, salary_type, hourly_rate)
		VALUES ($1, $2, $3, 'Hourly', 'active', 'hourly', 10)`, hourly, tenantID, companyID)
	mustExec(`INSERT INTO leave_types (id, tenant_id, company_id, name, is_paid) VALUES ($1, $2, $3, 'Unpaid', false)`, typeID, tenantID, companyID)
	// Mon 8 – Tue 9 June unpaid; Tuesday is a company holiday.
	mustExec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status)
		VALUES ('8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2010', $1, $2, $3, $4, '2026-06-08', '2026-06-09', 'approved')`, tenantID, companyID, salaried, typeID)
	mustExec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date)
		VALUES ('8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2011', $1, $2, 'Holiday', '2026-06-09')`, tenantID, companyID)
	mustExec(`INSERT INTO timesheets (id, tenant_id, company_id, name, employee_id, period_start, period_end, status)
		VALUES ('8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2012', $1, $2, 'June', $3, '2026-06-01', '2026-06-30', 'approved')`, tenantID, companyID, hourly)
	for _, e := range []struct {
		id, day, desc string // desc: the entry's source
		hours         float64
	}{
		{"8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2020", "2026-06-02", "attendance", 9},
		{"8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2021", "2026-06-02", "manual", 7},
		{"8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2022", "2026-06-03", "attendance", 6},
	} {
		mustExec(`INSERT INTO timesheet_entries (id, tenant_id, company_id, timesheet_id, work_date, hours, source, status)
			VALUES ($1, $2, $3, '8b2d1f63-6e1c-4d82-8d66-1a7a4c3b2012', $4::date, $5, $6, 'active')`, e.id, tenantID, companyID, e.day, e.hours, e.desc)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db), EventBus: events.NewBus()})
	if cal, ok := hrservice.NewService(deps).(plugincaps.HRCalendarPort); ok {
		deps.Registry.Register(plugincaps.CapHRCalendar, cal)
	}
	svc := payrollservice.New(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "00000000-0000-4000-8000-000000000601", Role: "tenant_admin"})
	res, err := svc.ProcessPayroll(scoped, payrolltypes.ProcessPayrollRequest{PeriodStart: "2026-06-01", PeriodEnd: "2026-06-30", RunNumber: "PR-HOLIDAY-1"})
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
	slip := func(empID string) (base, days, deduction, gross float64) {
		t.Helper()
		if err := db.QueryRow(ctx, `
			SELECT base_salary, unpaid_leave_days, unpaid_leave_deduction, gross_pay
			FROM payslips WHERE payroll_run_id = $1 AND employee_id = $2`, runID, empID).
			Scan(&base, &days, &deduction, &gross); err != nil {
			t.Fatalf("payslip %s: %v", empID, err)
		}
		return
	}
	// 22 Sun–Thu working days less the holiday: 4,200 / 21 = 200 a day, and
	// only Monday 8 June is docked.
	if base, days, deduction, gross := slip(salaried); base != 4200 || days != 1 || deduction != 200 || gross != 4000 {
		t.Fatalf("salaried payslip base=%v days=%v deduction=%v gross=%v, want 4200/1/200/4000", base, days, deduction, gross)
	}
	// 7 manual hours on 2 June (not the 9 attendance hours) + 6 on 3 June.
	if base, _, _, gross := slip(hourly); base != 130 || gross != 130 {
		t.Fatalf("hourly payslip base=%v gross=%v, want 130", base, gross)
	}
}

// TestExpenseApproveRejectIntegration approves (and accrues), reimburses and
// rejects single expenses through the finance service on the real schema.
func TestExpenseApproveRejectIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3001"
		approveID = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3002"
		rejectID  = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3003"
		ownID     = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3004"
		heldID    = "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3005"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Expense Decision Co")
	cleanup := func() {
		c := context.Background()
		if err := testutil.DeleteLedger(c, db, "company_id = $1", companyID); err != nil {
			t.Errorf("clean ledger: %v", err)
		}
		for _, q := range []string{
			`DELETE FROM approval_workflows WHERE company_id = $1`,
			`DELETE FROM expenses WHERE company_id = $1`,
			`DELETE FROM posting_accounts WHERE company_id = $1`,
			`DELETE FROM chart_of_accounts WHERE company_id = $1`,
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
	testutil.SeedAccounts(ctx, t, db, tenantID, companyID, []testutil.Account{
		{Code: "6900", Name: "General Expenses", Type: "expense", Subtype: "general_expense"},
		{Code: "2170", Name: "Employee Reimbursements Payable", Type: "liability", Subtype: "employee_payable"},
		{Code: "1010", Name: "Bank Account", Type: "asset", Subtype: "bank"},
	})
	for _, id := range []string{approveID, rejectID, heldID} {
		mustExec(`INSERT INTO expenses (id, tenant_id, company_id, category, description, amount, status, expense_date)
			VALUES ($1, $2, $3, 'Travel', 'Taxi', 40, 'pending', '2026-06-10')`, id, tenantID, companyID)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db})
	svc := financeservice.NewService(deps, finrepo.NewRepository(db))
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(svc, crudPort))
	registerIntegrationCorePorts(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-approver", Role: "tenant_admin"})

	if _, err := svc.ApproveExpense(scoped, financetypes.ApproveExpenseRequest{ExpenseID: approveID}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	var status, approvedBy string
	if err := db.QueryRow(ctx, `SELECT status, COALESCE(approved_by, '') FROM expenses WHERE id = $1`, approveID).Scan(&status, &approvedBy); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || approvedBy != "it-approver" {
		t.Fatalf("approved expense status=%q approved_by=%q", status, approvedBy)
	}
	var journals int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM journals WHERE company_id = $1 AND reference_id = $2`, companyID, approveID).Scan(&journals); err != nil {
		t.Fatal(err)
	}
	if journals != 1 {
		t.Fatalf("accrual journals = %d, want 1", journals)
	}
	if _, err := svc.ApproveExpense(scoped, financetypes.ApproveExpenseRequest{ExpenseID: approveID}); err == nil {
		t.Fatal("an approved expense was approved again")
	}

	// Reimbursing settles the employee reimbursements payable from the bank account, which the
	// chart lacks: the standard Bank Account is added for it.
	paid, err := svc.ReimburseExpense(scoped, financetypes.ReimburseExpenseRequest{ExpenseID: approveID, PaymentDate: "2026-06-20"})
	if err != nil {
		t.Fatalf("reimburse: %v", err)
	}
	var paidAt, reimbursedBy string
	if err := db.QueryRow(ctx, `SELECT status, COALESCE(to_char(paid_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), ''), COALESCE(reimbursed_by_id, '')
		FROM expenses WHERE id = $1`, approveID).Scan(&status, &paidAt, &reimbursedBy); err != nil {
		t.Fatal(err)
	}
	if status != "paid" || paidAt != "2026-06-20" || reimbursedBy != "it-approver" {
		t.Fatalf("reimbursed expense status=%q paid_at=%q reimbursed_by=%q", status, paidAt, reimbursedBy)
	}
	type line struct {
		code          string
		debit, credit float64
	}
	var lines []line
	rows, err := db.Query(ctx, `SELECT a.account_code, l.debit, l.credit FROM transaction_ledgers l
		JOIN journals j ON j.id = l.journal_id
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE j.company_id = $1 AND j.dedupe_key = $2
		ORDER BY a.account_code`, companyID, financeservice.ExpenseReimbursementKey(approveID))
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.code, &l.debit, &l.credit); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	rows.Close()
	if len(lines) != 2 || lines[0] != (line{"1010", 0, 40}) || lines[1] != (line{"2170", 40, 0}) {
		t.Fatalf("reimbursement lines = %+v; want Dr 2170 employee reimbursements payable / Cr 1010 bank", lines)
	}
	if paid["journal_id"] == nil || paid["journal_id"] == "" {
		t.Fatalf("reimbursement result = %+v", paid)
	}
	again, err := svc.ReimburseExpense(scoped, financetypes.ReimburseExpenseRequest{ExpenseID: approveID})
	if err != nil || again["already_paid"] != true {
		t.Fatalf("second reimbursement = %+v, %v", again, err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM journals WHERE company_id = $1`, companyID).Scan(&journals); err != nil {
		t.Fatal(err)
	}
	if journals != 2 {
		t.Fatalf("journals after reimbursing twice = %d, want accrual + one payment", journals)
	}

	// A pending expense whose approval request was rejected is not approved
	// around that decision.
	mustExec(`INSERT INTO approval_workflows (id, tenant_id, company_id, entity_type, entity_id, status, current_level, required_approvers, approvals)
		VALUES ($1, $2, $3, 'expense', $4, 'rejected', 1, '[]', '[]')`, "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b3020", tenantID, companyID, heldID)
	if _, err := svc.ApproveExpense(scoped, financetypes.ApproveExpenseRequest{ExpenseID: heldID}); err == nil {
		t.Fatal("an expense was approved around its rejected approval request")
	}

	if _, err := svc.RejectExpense(scoped, financetypes.RejectExpenseRequest{ExpenseID: rejectID, Reason: "no receipt"}); err != nil {
		t.Fatalf("reject: %v", err)
	}
	var reason string
	if err := db.QueryRow(ctx, `SELECT status, COALESCE(rejection_reason, '') FROM expenses WHERE id = $1`, rejectID).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "rejected" || reason != "no receipt" {
		t.Fatalf("rejected expense status=%q reason=%q", status, reason)
	}

	// The repository stamps who filed an expense; its filer cannot decide it.
	own, err := entityRepo.Create(scoped, "Expense", map[string]any{
		"id": ownID, "category": "Travel", "description": "Own taxi", "amount": 25, "status": "pending", "expense_date": "2026-06-11",
	})
	if err != nil {
		t.Fatalf("create own expense: %v", err)
	}
	if own["created_by_id"] != "it-approver" {
		t.Fatalf("created_by_id = %v, want it-approver", own["created_by_id"])
	}
	if _, err := svc.ApproveExpense(scoped, financetypes.ApproveExpenseRequest{ExpenseID: ownID}); err == nil {
		t.Fatal("the filer approved their own expense")
	}
}

func TestCompanyHolidayEntityHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	runResidualEntityCreateList(t, "CompanyHoliday", map[string]any{
		"id": "8b2d1f63-6e1c-4d82-8d66-1a7a4c3b4001", "name": "National Day", "holiday_date": "2026-10-06",
	})
}
