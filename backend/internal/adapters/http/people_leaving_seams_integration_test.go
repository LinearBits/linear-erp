//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authmodule "github.com/LinearBits/linear-erp/internal/modules/auth"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// withAccounts gives the flow the real login side: an employment that ends
// closes the login or takes the company's roles.
func (f *payrollFlow) withAccounts() {
	f.t.Helper()
	users := authrepo.NewUserRepository(f.db)
	accounts := identity.New(f.db)
	f.deps.Registry.Register(plugincaps.CapHRAccounts, plugincaps.HRAccountsPort(accounts))
	deps := httpTestDepsWith(f.deps.CRUD, pluginkit.ServiceDeps{
		Config: testutil.Config(), JWT: platformauth.NewJWTManager("integration-test-secret", time.Hour), EventBus: events.NewBus(),
		TxMgr: typedrepo.NewTxManager(f.db), DB: f.db,
	})
	deps.Registry = f.deps.Registry
	auth := authmodule.NewServices(deps, users, authmodule.WithRefreshStore(platformauth.NewMemoryRefreshTokenStore()), authmodule.WithCompanyAccess(dbgen.New(f.db)))
	f.deps.Registry.Register(plugincaps.CapUserWrite, authcapabilities.NewUserWritePort(users, auth.Users, auth.Credentials, auth.RBAC))
}

func (f *payrollFlow) login(roles map[string]string) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, id, f.tenantID, id+"@example.test")
	for company, role := range roles {
		f.exec(`INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active) VALUES ($1, $2, $3, NULLIF($4, ''), $5, true)`, uuid.NewString(), id, f.tenantID, company, role)
	}
	f.t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM user_roles WHERE tenant_id = $1`, f.tenantID)
	})
	return id
}

func (f *payrollFlow) secondCompany() string {
	f.t.Helper()
	id := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, f.t, f.db, f.tenantID, id, "Payroll Flow Tenant", "Second Co")
	f.t.Cleanup(func() {
		for _, table := range []string{"user_roles", "employees"} {
			_, _ = f.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
		_, _ = f.db.Exec(context.Background(), `DELETE FROM companies WHERE id = $1`, id)
	})
	return id
}

func (f *payrollFlow) loginStatus(user string) any {
	f.t.Helper()
	return f.row(`SELECT status FROM workspace_members WHERE id = $1`, user)["status"]
}

// The job that ends employments leaves a workspace somebody who can run it,
// takes only the roles of the company somebody left, and touches no customer.
func TestLeaverJobAndLogins(t *testing.T) {
	f := newPayrollFlow(t)
	f.withAccounts()
	second := f.secondCompany()
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-01")
	left := map[string]any{"termination_date": "2026-05-31", "leaving_status": "resigned"}
	leaver := func(name, user string) string {
		row := map[string]any{"user_id": user}
		for k, v := range left {
			row[k] = v
		}
		return f.employee(name, row)
	}

	owner := f.login(map[string]string{"": "tenant_admin"})
	ownerRecord := leaver("Only owner", owner)
	clerk := f.login(map[string]string{f.companyID: "cashier"})
	clerkRecord := leaver("Clerk", clerk)
	auditor := f.login(map[string]string{f.companyID: "manager", second: "accountant"})
	auditorRecord := leaver("Keeps the second company's books", auditor)
	shopper := f.login(map[string]string{"": "customer"})

	err := job.RunAt(f.ctx, f.today("2026-06-01"))
	t.Logf("run: %v", err)

	require.Equal(t, "active", f.loginStatus(owner), "the workspace's only owner")
	require.Equal(t, "active", f.row(`SELECT employment_status FROM employees WHERE id = $1`, ownerRecord)["employment_status"])
	require.Equal(t, "inactive", f.loginStatus(clerk))
	require.Equal(t, "resigned", f.row(`SELECT employment_status FROM employees WHERE id = $1`, clerkRecord)["employment_status"])
	require.Equal(t, "active", f.loginStatus(shopper))
	require.Equal(t, "resigned", f.row(`SELECT employment_status FROM employees WHERE id = $1`, auditorRecord)["employment_status"])
	require.Equal(t, 0, f.count(`SELECT count(*) FROM user_roles WHERE member_id = $1 AND company_id = $2 AND is_active`, auditor, f.companyID))
	require.Equal(t, "active", f.loginStatus(auditor), "still has a role in the second company")
	require.Equal(t, 1, f.count(`SELECT count(*) FROM user_roles WHERE member_id = $1 AND company_id = $2 AND is_active`, auditor, second))
}

// The leave somebody booked for after their last day is not taken: it is paid
// out with the rest, once, and the days they did take are not.
func TestSettlementPaysLeaveBookedAfterTheLastDay(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-20")
	f.leaverSettings()
	annual := f.paidOutLeave("Annual", "balance", 24)
	mona := f.employee("Mona", map[string]any{"salary": 3000, "hire_date": "2024-07-01"})
	book := func(from, to string) string {
		id := uuid.NewString()
		f.exec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status) VALUES ($1, $2, $3, $4, $5, $6, $7, 'pending')`,
			id, f.tenantID, f.companyID, mona, annual, from, to)
		f.call(flowApprover, "approveLeaveRequest", map[string]any{"id": id})
		return id
	}
	balance := func() any { return f.row(`SELECT balance FROM leave_balances WHERE employee_id = $1`, mona)["balance"] }
	// Sunday 28 June to Thursday 2 July, and a week in August.
	across, august := book("2026-06-28", "2026-07-02"), book("2026-08-02", "2026-08-06")
	require.EqualValues(t, 14, balance())
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"employment_status": "resigned", "termination_date": "2026-06-30"}))

	draft := f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona})
	require.EqualValues(t, 21, draft["lines"].([]any)[0].(map[string]any)["days"], "24 less the three taken in June")
	require.EqualValues(t, 14, balance(), "a draft moves nothing")
	f.call(flowApprover, "approveFinalSettlement", map[string]any{"id": draft["id"]})
	require.EqualValues(t, 0, balance())
	require.Equal(t, "cancelled", f.row(`SELECT status FROM leave_requests WHERE id = $1`, august)["status"])
	taken := f.row(`SELECT status, end_date, days, deducted_days FROM leave_requests WHERE id = $1`, across)
	require.Equal(t, map[string]any{"status": "approved", "end_date": "2026-06-30", "days": 3.0, "deducted_days": map[string]any{"2026": 3.0}}, taken)

	f.call(flowApprover, "cancelFinalSettlement", map[string]any{"id": draft["id"], "reason": "she stays"})
	require.EqualValues(t, 21, balance())
	again := f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona})
	require.EqualValues(t, 21, again["lines"].([]any)[0].(map[string]any)["days"])
}

// A planned change that could not take effect on its day does not come back
// over a later one.
func TestDatedChangesTakeEffectInOrder(t *testing.T) {
	f := newPayrollFlow(t)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-01")
	boss, omar := f.employee("Boss", nil), f.employee("Omar", map[string]any{"job_title": "Clerk"})
	f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-10", "job_title": "Team lead", "manager_id": boss})
	f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-15", "job_title": "Head of sales"})
	f.exec(`UPDATE employees SET archived = true WHERE id = $1`, boss)
	require.Error(t, job.RunAt(f.ctx, f.today("2026-06-16")))
	require.Equal(t, "Clerk", f.row(`SELECT job_title FROM employees WHERE id = $1`, omar)["job_title"])
	require.Contains(t, f.refused(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-16", "job_title": "Director"}, http.StatusConflict), "2026-06-10")
	f.exec(`UPDATE employees SET archived = false WHERE id = $1`, boss)
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-17")))
	now := f.row(`SELECT job_title, manager_id FROM employees WHERE id = $1`, omar)
	require.Equal(t, map[string]any{"job_title": "Head of sales", "manager_id": boss}, now)
}

// Somebody settled and hired again in the same year earns leave from the new
// start: what the first settlement paid, and what was never earned, is gone.
func TestLeaveStartsAgainAfterASettledLeaverIsRehired(t *testing.T) {
	f := newPayrollFlow(t)
	f.leaverSettings()
	yearly, monthly := f.paidOutLeave("Yearly", "earned", 24), f.paidOutLeave("Monthly", "earned", 12)
	f.exec(`UPDATE leave_types SET accrual_method = 'monthly' WHERE id = $1`, monthly)
	f.today("2026-06-30")
	mona := f.employee("Mona", map[string]any{"salary": 3000, "hire_date": "2024-07-01"})
	for id, balance := range map[string]int{yearly: 20, monthly: 12} {
		f.exec(`INSERT INTO leave_balances (id, tenant_id, company_id, employee_id, leave_type_id, year, balance, used_days) VALUES ($1, $2, $3, $4, $5, 2026, $6, 0)`,
			uuid.NewString(), f.tenantID, f.companyID, mona, id, balance)
	}
	leaveDays := func(draft map[string]any) map[string]any {
		out := map[string]any{}
		for _, raw := range draft["lines"].([]any) {
			if line := raw.(map[string]any); line["days"] != nil && line["leave_type_id"] != nil {
				out[line["name"].(string)] = line["days"]
			}
		}
		return out
	}
	leave := func(day string) map[string]any {
		require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"employment_status": "resigned", "termination_date": day}))
		return f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona})
	}
	first := leave("2026-06-30")
	require.Equal(t, map[string]any{"Unused leave: Yearly": 8.0, "Unused leave: Monthly": 6.0}, leaveDays(first))
	f.call(flowApprover, "approveFinalSettlement", map[string]any{"id": first["id"]})
	require.Equal(t, http.StatusConflict, f.edit("Employee", mona, map[string]any{"employment_status": "active"}), "not while the settlement waits to be paid")
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "run_type": "final", "employee_ids": []string{mona}})
	f.approveRun(run["id"])

	f.today("2026-09-01")
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"employment_status": "active"}))
	f.today("2026-11-30")
	second := leave("2026-11-30")
	require.NotEqual(t, first["id"], second["id"])
	require.Equal(t, map[string]any{"Unused leave: Yearly": 6.0, "Unused leave: Monthly": 3.0}, leaveDays(second), "September to November")
}

// Somebody who leaves in the month of a raise, with unpaid days and a loan: each
// day is paid at the pay of that day, the settlement at the pay of the last one,
// and the final run takes the whole loan.
func TestLeaverWithARaiseUnpaidDaysAndALoan(t *testing.T) {
	f := newPayrollFlow(t)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-10")
	f.leaverSettings()
	annual := f.paidOutLeave("Annual", "balance", 24)
	mona := f.employee("Mona", map[string]any{"salary": 3000, "hire_date": "2025-01-01"})
	f.exec(`INSERT INTO leave_balances (id, tenant_id, company_id, employee_id, leave_type_id, year, balance, used_days) VALUES ($1, $2, $3, $4, $5, 2026, 6, 18)`,
		uuid.NewString(), f.tenantID, f.companyID, mona, annual)
	loan := f.lent(mona, 600, 100, "2026-06-30", "2026-06-10")
	unpaid := f.leaveType("Unpaid", false)
	f.exec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status) VALUES ($1, $2, $3, $4, $5, '2026-06-22', '2026-06-23', 'approved')`,
		uuid.NewString(), f.tenantID, f.companyID, mona, unpaid)
	f.call(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary": 3600, "reason": "Promotion"})
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"employment_status": "resigned", "termination_date": "2026-06-24"}))

	draft := f.call(flowRunner, "prepareFinalSettlement", map[string]any{"employee_id": mona})
	require.EqualValues(t, 3600, draft["month_pay"], "the pay of the last day, planned or in force")
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-16")))
	require.EqualValues(t, 3600, f.row(`SELECT salary FROM employees WHERE id = $1`, mona)["salary"])
	f.call(flowApprover, "approveFinalSettlement", map[string]any{"id": draft["id"]})
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-25")))
	require.Equal(t, "resigned", f.row(`SELECT employment_status FROM employees WHERE id = $1`, mona)["employment_status"])

	run := f.run(june(map[string]any{"run_type": "final", "employee_ids": []string{mona}}))
	slip := f.slip(run["id"], mona)
	settled := draft["total_pay"].(float64)
	require.InDelta(t, 1500+1080-327.27+settled, slip["gross_pay"], 0.001)
	require.EqualValues(t, 600, slip["total_deductions"])
	f.approveRun(run["id"])
	require.EqualValues(t, 0, f.storedLoan(loan)["outstanding"])
	require.Equal(t, 0, f.count(`SELECT count(*) FROM payroll_pay_items WHERE employee_id = $1 AND status = 'approved'`, mona))
}

// The cost of a month goes to the department somebody was in at the end of it,
// also when they moved before the run was approved, or a move inside the month
// has not taken effect yet.
func TestPayrollCostStaysWithTheDepartmentOfThePeriod(t *testing.T) {
	f := newPayrollFlow(t)
	t.Cleanup(func() {
		for _, table := range []string{"departments", "cost_centers"} {
			_, _ = f.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
	})
	department := func(code string) (id, center string) {
		id, center = uuid.NewString(), uuid.NewString()
		f.exec(`INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, $4, $4, 'department', 'active')`, center, f.tenantID, f.companyID, code)
		f.exec(`INSERT INTO departments (id, tenant_id, company_id, name, cost_center) VALUES ($1, $2, $3, $4, $4)`, id, f.tenantID, f.companyID, code)
		return id, center
	}
	kitchen, kitchenCosts := department("KITCHEN")
	counter, counterCosts := department("COUNTER")
	office, officeCosts := department("OFFICE")
	f.today("2026-06-20")
	cook := f.employee("Cook", map[string]any{"salary": 3000, "department_id": kitchen})
	newcomer := f.employee("Newcomer", map[string]any{"salary": 1000})
	waiter := f.employee("Waiter", map[string]any{"salary": 2000, "department_id": counter})
	move := func(who, from, to string) {
		f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": who, "effective_from": from, "department_id": to, "reason": "Transfer"})
	}
	run := f.run(payJune)
	move(waiter, "2026-06-28", office)
	f.today("2026-07-02")
	move(cook, "2026-07-01", counter)
	move(newcomer, "2026-07-01", counter)
	move(cook, "2026-07-02", office)
	f.approveRun(run["id"])

	rows, err := f.db.Query(f.ctx, `SELECT COALESCE(l.cost_center_id, ''), SUM(l.debit - l.credit)::float8 FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
		JOIN chart_of_accounts a ON a.id = l.account_id WHERE j.company_id = $1 AND j.dedupe_key = $2 AND a.account_type = 'expense' GROUP BY 1`, f.companyID, "payroll-run:"+run["id"].(string))
	require.NoError(t, err)
	defer rows.Close()
	booked := map[string]float64{}
	for rows.Next() {
		var center string
		var amount float64
		require.NoError(t, rows.Scan(&center, &amount))
		booked[center] = amount
	}
	require.NoError(t, rows.Err())
	require.Equal(t, map[string]float64{kitchenCosts: 3000, officeCosts: 2000, "": 1000}, booked)
	require.NotContains(t, booked, counterCosts)
}
