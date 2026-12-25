//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/auth"
	authcap "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	hrtypes "github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func (f *payrollFlow) today(day string) time.Time {
	f.t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	require.NoError(f.t, err)
	f.clock.Fixed = at.Add(12 * time.Hour)
	return f.clock.Fixed
}

// A raise from a day on is planned, takes effect on its day through a job that
// is safe to rerun, and payroll pays each day of the month at its own salary,
// whether the run is made before or after the day.
func TestDatedPayChangeTakesEffectOnItsDay(t *testing.T) {
	f := newPayrollFlow(t)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-01")
	mona := f.employee("Mona", map[string]any{"salary": 3000})
	sami := f.employee("Sami", map[string]any{"salary": 2000})

	raise := map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary": 3600, "reason": "promotion"}
	f.refused(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary": 3600}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2024-06-16", "salary": 3600, "reason": "x"}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary": 3000, "reason": "x"}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary_type": "hourly", "reason": "x"}, http.StatusUnprocessableEntity)
	planned := f.call(flowRunner, "changeEmployeePay", raise)
	require.Equal(t, "scheduled", planned["status"])
	f.refused(flowRunner, "changeEmployeePay", raise, http.StatusConflict)
	require.EqualValues(t, 3000, f.row(`SELECT salary FROM employees WHERE id = $1`, mona)["salary"])

	// Calculated before the day: June already pays the raise from the 16th.
	june := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"}
	run := f.run(june)
	require.EqualValues(t, 3300, f.slip(run["id"], mona)["gross_pay"])
	require.EqualValues(t, 2000, f.slip(run["id"], sami)["gross_pay"])
	require.Equal(t, 2, f.count(`SELECT count(*) FROM payslip_lines WHERE payslip_id = $1 AND line_type = 'base'`, f.slip(run["id"], mona)["id"]))
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})

	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-15")))
	require.EqualValues(t, 3000, f.row(`SELECT salary FROM employees WHERE id = $1`, mona)["salary"])

	// Two servers at once on the day, and once more after.
	at := f.today("2026-06-16")
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = job.RunAt(f.ctx, at) })
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.NoError(t, job.RunAt(f.ctx, at))
	require.EqualValues(t, 3600, f.row(`SELECT salary FROM employees WHERE id = $1`, mona)["salary"])
	stored := f.row(`SELECT status, previous, applied_at IS NOT NULL AS stamped FROM employee_changes WHERE id = $1`, planned["id"])
	require.Equal(t, "applied", stored["status"])
	require.Equal(t, true, stored["stamped"])
	require.EqualValues(t, 3000, stored["previous"].(map[string]any)["salary"])
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employee_changes WHERE employee_id = $1`, mona), "applying a change is not an edit")

	// Calculated after the day: the same June, and May at the old salary.
	may := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-31"})
	require.EqualValues(t, 3000, f.slip(may["id"], mona)["gross_pay"])
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": may["id"]})
	run = f.run(june)
	require.EqualValues(t, 3300, f.slip(run["id"], mona)["gross_pay"])

	// It took effect: only a later day is left, and a correction of the record
	// is kept in the history and counts from the same day.
	f.refused(flowRunner, "cancelEmployeeChange", map[string]any{"id": planned["id"]}, http.StatusConflict)
	f.refused(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-10", "salary": 3700, "reason": "x"}, http.StatusConflict)
	require.Equal(t, http.StatusOK, f.edit("Employee", mona, map[string]any{"salary": 3900}))
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
	run = f.run(june)
	require.EqualValues(t, 1500+1950, f.slip(run["id"], mona)["gross_pay"])
	history := f.call(flowRunner, "getEmployeeChanges", map[string]any{"employee_id": mona})["changes"].([]any)
	require.Len(t, history, 2)
	require.Equal(t, "edit", history[0].(map[string]any)["source"])
}

func TestDatedJobChangeAndLeaver(t *testing.T) {
	f := newPayrollFlow(t)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-01")
	boss, omar := f.employee("Boss", map[string]any{"salary": 5000}), f.employee("Omar", map[string]any{"salary": 2000, "job_title": "Clerk"})
	sales := uuid.NewString()
	f.exec(`INSERT INTO departments (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Sales')`, sales, f.tenantID, f.companyID)
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `UPDATE employees SET department_id = NULL WHERE tenant_id = $1`, f.tenantID)
		_, _ = f.db.Exec(context.Background(), `DELETE FROM departments WHERE tenant_id = $1`, f.tenantID)
	})

	f.refused(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-10", "manager_id": omar}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-10", "department_id": uuid.NewString()}, http.StatusUnprocessableEntity)
	f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-10", "job_title": "Team lead", "department_id": sales, "manager_id": boss})
	later := f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-07-10", "job_title": "Head of sales"})
	dropped := f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": omar, "effective_from": "2026-06-20", "job_title": "Mistake"})
	f.call(flowRunner, "cancelEmployeeChange", map[string]any{"id": dropped["id"]})
	f.call(flowRunner, "cancelEmployeeChange", map[string]any{"id": dropped["id"]})
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-21")))
	now := f.row(`SELECT job_title, department_id, manager_id FROM employees WHERE id = $1`, omar)
	require.Equal(t, map[string]any{"job_title": "Team lead", "department_id": sales, "manager_id": boss}, now)

	// Omar resigns with a month of notice: he works on, is paid to his last
	// day, and the change planned for after it falls away with the job that
	// ends his employment the day after.
	f.exec(`UPDATE employees SET badge_id = 'B-1', pos_role = 'cashier' WHERE id = $1`, omar)
	require.Equal(t, http.StatusOK, f.edit("Employee", omar, map[string]any{"employment_status": "resigned", "termination_date": "2026-06-30"}))
	state := f.row(`SELECT employment_status, leaving_status, badge_id FROM employees WHERE id = $1`, omar)
	require.Equal(t, map[string]any{"employment_status": "active", "leaving_status": "resigned", "badge_id": "B-1"}, state)
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-30")))
	require.Equal(t, "active", f.row(`SELECT employment_status FROM employees WHERE id = $1`, omar)["employment_status"])
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-07-01")))
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-07-01")))
	state = f.row(`SELECT employment_status, leaving_status, badge_id, termination_date FROM employees WHERE id = $1`, omar)
	require.Equal(t, map[string]any{"employment_status": "resigned", "leaving_status": nil, "badge_id": nil, "termination_date": "2026-06-30"}, state)
	require.Equal(t, "cancelled", f.row(`SELECT status FROM employee_changes WHERE id = $1`, later["id"])["status"])
	require.Equal(t, 1, f.count(`SELECT count(*) FROM event_outbox WHERE company_id = $1 AND entity_id = $2 AND event_type = 'employee.terminated'`, f.companyID, omar))

	// Access closed early: the login and till go now, pay runs to the last day.
	require.Equal(t, http.StatusOK, f.edit("Employee", boss, map[string]any{"employment_status": "terminated", "termination_date": "2026-07-15"}))
	require.Equal(t, "terminated", f.call(flowRunner, "closeEmployeeAccess", map[string]any{"employee_id": boss})["employment_status"])
	f.refused(flowRunner, "closeEmployeeAccess", map[string]any{"employee_id": boss}, http.StatusConflict)
	july := f.run(map[string]any{"period_start": "2026-07-01", "period_end": "2026-07-31", "pay_date": "2026-07-31"})
	require.InDelta(t, 5000*15/31.0, f.slip(july["id"], boss)["gross_pay"], 0.01)
}

// A last day nobody marked as a departure ends the employment when it has just
// passed. One that passed long ago is an old record: signing people out over it
// on the job's first run would lock out somebody who stayed.
func TestLeaverJobLeavesOldLastDaysToAPerson(t *testing.T) {
	f := newPayrollFlow(t)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	f.today("2026-06-01")
	stayed, contract, noticed := f.employee("Stayed", nil), f.employee("Contract", nil), f.employee("Noticed", nil)
	f.exec(`UPDATE employees SET termination_date = '2025-12-31' WHERE id = $1`, stayed)
	f.exec(`UPDATE employees SET termination_date = '2026-05-30' WHERE id = $1`, contract)
	f.exec(`UPDATE employees SET termination_date = '2026-04-30', leaving_status = 'resigned' WHERE id = $1`, noticed)
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-01")))
	for id, want := range map[string]string{stayed: "active", contract: "terminated", noticed: "resigned"} {
		require.Equal(t, want, f.row(`SELECT employment_status FROM employees WHERE id = $1`, id)["employment_status"])
	}
}

// payDeniedPort lets everything through but pay.
type payDeniedPort struct{ permissiveIntegrationAuthPort }

func (payDeniedPort) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "employeecompensation" {
		return apperr.Forbidden("no pay")
	}
	return nil
}

func TestEmployeeChangesStayInTheirCompanyAndHidePay(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-01")
	account := uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, account, f.tenantID, account+"@example.test")
	mona := f.employee("Mona", map[string]any{"salary": 3000, "user_id": account})
	pay := f.call(flowRunner, "changeEmployeePay", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "salary": 3600, "reason": "promotion"})
	f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "job_title": "Lead"})

	// Another tenant and another company of this one find neither.
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM companies WHERE id = $1`, otherCompany)
		_, _ = f.db.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, otherTenant)
	})
	for _, scope := range [][2]string{{otherTenant, otherCompany}, {f.tenantID, otherCompany}} {
		for fn, body := range map[string]map[string]any{
			"getEmployeeChanges": {"employee_id": mona}, "cancelEmployeeChange": {"id": pay["id"]},
			"changeEmployeePay": {"employee_id": mona, "effective_from": "2026-06-20", "salary": 1, "reason": "x"}, "closeEmployeeAccess": {"employee_id": mona},
		} {
			rec := f.serve(f.fns, scope[0], scope[1], flowRunner, http.MethodPost, "/"+fn, body)
			require.Equal(t, http.StatusNotFound, rec.Code, "%s: %s", fn, rec.Body.String())
		}
	}
	require.Equal(t, 2, f.count(`SELECT count(*) FROM employee_changes WHERE employee_id = $1 AND status = 'scheduled'`, mona))

	f.requireTenantOnly("employee_changes")

	hidden := f.peopleSeenBy(payDeniedPort{})
	asOther := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-hr", Role: "manager"})
	seen, err := hidden.GetEmployeeChanges(asOther, hrtypes.EmployeeRequest{EmployeeID: mona})
	require.NoError(t, err)
	require.True(t, seen.PayHidden)
	require.Len(t, seen.Changes, 1)
	require.Equal(t, "job", seen.Changes[0].Kind)
	_, err = hidden.CancelEmployeeChange(asOther, hrtypes.CancelEmployeeChangeRequest{ID: pay["id"].(string)})
	require.True(t, apperr.IsForbidden(err), "%v", err)
	own, err := hidden.GetEmployeeChanges(tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: account, Role: "employee"}), hrtypes.EmployeeRequest{EmployeeID: mona})
	require.NoError(t, err)
	require.False(t, own.PayHidden)
	require.Len(t, own.Changes, 2)
}

// A role that sees its own records only does not read, plan or call off a
// change of a colleague.
func TestPlannedChangesOfAColleagueStayTheirs(t *testing.T) {
	f := newPayrollFlow(t)
	f.today("2026-06-01")
	mona := f.employee("Mona", map[string]any{"salary": 3000})
	planned := f.call(flowRunner, "changeEmployeeJob", map[string]any{"employee_id": mona, "effective_from": "2026-06-16", "job_title": "Team lead", "reason": "warned twice"})
	own := seedCustomRole(f.ctx, t, f.db, f.tenantID, `{}`, "employee:view", "employee:edit")
	f.exec(`UPDATE roles SET data_scope = '{"type":"own"}' WHERE id = $1`, own)

	people := f.peopleSeenBy(authcap.NewAuthorizationPort(f.deps.CRUD, authcap.NewAuthcorePermissionEngine()))
	as := func(role, roleID string) context.Context {
		return tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-colleague", Role: role, RoleID: roleID})
	}
	id, _ := planned["id"].(string)
	file, planning, calling := hrtypes.EmployeeRequest{EmployeeID: mona}, hrtypes.ChangeEmployeeJobRequest{EmployeeID: mona, EffectiveFrom: "2026-06-20", JobTitle: new("Clerk")}, hrtypes.CancelEmployeeChangeRequest{ID: id}

	_, err := people.GetEmployeeChanges(as("sales_rep", ""), file)
	require.Equal(t, http.StatusNotFound, apperr.HTTPStatus(err), "a sales rep reads why a colleague moves: %v", err)
	_, err = people.GetEmployeeChanges(as("employee", own), file)
	require.Equal(t, http.StatusNotFound, apperr.HTTPStatus(err), "%v", err)
	_, err = people.ChangeEmployeeJob(as("employee", own), planning)
	require.Equal(t, http.StatusNotFound, apperr.HTTPStatus(err), "%v", err)
	_, err = people.CancelEmployeeChange(as("employee", own), calling)
	require.Equal(t, http.StatusNotFound, apperr.HTTPStatus(err), "%v", err)
	_, err = people.CloseEmployeeAccess(as("employee", own), file)
	require.Equal(t, http.StatusNotFound, apperr.HTTPStatus(err), "%v", err)

	seen, err := people.GetEmployeeChanges(as("manager", ""), file)
	require.NoError(t, err)
	require.Len(t, seen.Changes, 1)
	_, err = people.CancelEmployeeChange(as("manager", ""), calling)
	require.NoError(t, err)
}

// Ending somebody's employment closes their login, so nobody ends that of an
// account above their own. A last working day does the same once it is over:
// it is not a way around the rule.
func TestALastDayDoesNotCloseAHigherLogin(t *testing.T) {
	f := newPayrollFlow(t)
	port := f.deps.CRUD
	users := authrepo.NewUserRepository(f.db)
	accounts := auth.NewServices(httpTestDepsWith(port, pluginkit.ServiceDeps{
		DB: f.db, TxMgr: f.deps.TxMgr, Config: testutil.Config(), JWT: platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0),
	}), users)
	f.deps.Registry.Register(plugincaps.CapUserWrite, authcap.NewUserWritePort(users, accounts.Users, accounts.Credentials, accounts.RBAC))
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM user_roles WHERE tenant_id = $1`, f.tenantID)
	})
	person := func(name, role string) (user, employee string) {
		employee, user = f.employee(name, nil), uuid.NewString()
		f.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, status, employee_id, default_company_id, default_tenant_id) VALUES ($1, $2, $3, $4, 'active', $5, $6, $2)`,
			user, f.tenantID, user+"@example.test", name, employee, f.companyID)
		f.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, status, is_active) VALUES ($1, $2, $3, $4, $5, 'active', true)`,
			uuid.NewString(), f.tenantID, f.companyID, user, role)
		f.exec(`UPDATE employees SET user_id = $1 WHERE id = $2`, user, employee)
		return user, employee
	}
	owner, ownersRecord := person("Olga Owner", "owner")
	_, secondOwners := person("Omar Owner", "owner")
	manager, managersRecord := person("Mona Manager", "manager")
	clerk, clerksRecord := person("Carl Clerk", "cashier")
	asManager := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: manager, Role: "manager"})
	job := hrservice.NewEmploymentDayJob(f.db, f.people, nil)
	today := f.today("2026-06-10")
	login := func(user string) string {
		return conv.AsString(f.row(`SELECT status FROM workspace_members WHERE id = $1`, user)["status"])
	}

	_, err := f.people.Employees().Update(asManager, ownersRecord, map[string]any{"employment_status": "terminated"})
	require.True(t, apperr.IsForbidden(err), "at once: %v", err)
	for name, patch := range map[string]map[string]any{
		"leaves on a later day": {"employment_status": "terminated", "termination_date": "2026-06-11"},
		"a contract's last day": {"termination_date": "2026-06-12"},
		"a day just gone":       {"termination_date": "2026-06-09"},
	} {
		if _, err := f.people.Employees().Update(asManager, ownersRecord, patch); !apperr.IsForbidden(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err = f.people.Employees().Update(asManager, ownersRecord, map[string]any{"job_title": "Founder"})
	require.NoError(t, err)
	for _, record := range []string{clerksRecord, managersRecord} {
		_, err = f.people.Employees().Update(asManager, record, map[string]any{"employment_status": "resigned", "termination_date": "2026-06-12"})
		require.NoError(t, err)
	}
	asOwner := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: owner, Role: "owner"})
	_, err = f.people.Employees().Update(asOwner, secondOwners, map[string]any{"termination_date": "2026-12-31"})
	require.NoError(t, err)

	require.NoError(t, job.RunAt(f.ctx, today.AddDate(0, 0, 4)))
	require.Equal(t, "active", login(owner))
	require.Equal(t, "inactive", login(clerk))
	require.Equal(t, "inactive", login(manager), "their own resignation")
}
