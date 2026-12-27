//go:build integration

package app

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// What the company's own rules say about its people is what happens to them, on
// every route that decides it, from the moment a rule is published until it is
// turned off. Without one everything is as it always was.
func TestFlowsPeople(t *testing.T) {
	f := newPeopleFlow(t)
	t.Run("leave is put to its rule again when it is approved", func(t *testing.T) { f.in(t).leaveRule() })
	t.Run("who approves leave", func(t *testing.T) { f.in(t).leaveApproval() })
	t.Run("the hours of a timesheet, day by day", func(t *testing.T) { f.in(t).overtimeRule() })
	t.Run("who approves a timesheet", func(t *testing.T) { f.in(t).timesheetApproval() })
	t.Run("who approves a payroll run", func(t *testing.T) { f.in(t).payrollApproval() })
	t.Run("the limits of a roster", func(t *testing.T) { f.in(t).rosterRule() })
	t.Run("what a sale and an invoice earn", func(t *testing.T) { f.in(t).commissionRule() })
	t.Run("commission of a cancelled invoice", func(t *testing.T) { f.in(t).clawbackRule() })
	t.Run("tips paid out", func(t *testing.T) { f.in(t).tipRule() })
}

// peopleFlow is a shop with Friday and Saturday off and a chart of accounts,
// whose sellers earn a tenth of an invoice.
type peopleFlow struct{ *flowCompany }

func newPeopleFlow(t *testing.T) peopleFlow {
	c := newFlowCompany(t, 1)
	c.soon("the built-in rules are there", func() bool {
		return c.count("platform_logic_templates WHERE logic_key = 'timesheets.overtime_policy'") > 0
	})
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("the settings of HR", c.do(c.first, "updateHRSettings", map[string]any{
		"weekend_days": []string{"friday", "saturday"}, "overtime_enabled": true, "overtime_after_hours": 8, "overtime_multiplier": 1.5,
		"overtime_timesheet_rule": true,
	}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{"name": "Home", "country_code": "US", "is_default": true}), http.StatusCreated)
	c.must("a public holiday", c.create(c.first, "CompanyHoliday", map[string]any{"name": "Founders' day", "holiday_date": "2026-06-17"}), http.StatusCreated)
	c.exec(`INSERT INTO payroll_tax_brackets (id, tenant_id, company_id, name, rate, sort_order) VALUES (gen_random_uuid()::text, $1, $2, 'No income tax', 0, 0)`,
		c.tenantID, c.companyID)
	c.must("a commission rule", c.create(c.first, "CommissionRule", map[string]any{
		"name": "Sellers", "status": "active", "commission_type": "percentage", "rate_percent": 10, "earn_on": "issued",
	}), http.StatusCreated)
	return peopleFlow{c}
}

func (f peopleFlow) in(t *testing.T) peopleFlow { return peopleFlow{f.flowCompany.in(t)} }

func (f peopleFlow) employee(fields map[string]any) any {
	f.t.Helper()
	row := map[string]any{"full_name": "Basil " + uuid.NewString()[:8], "first_name": "Basil", "last_name": "Nour", "hire_date": "2025-01-01", "salary": 1000, "salary_type": "monthly"}
	maps.Copy(row, fields)
	return f.must("an employee", f.create(f.first, "Employee", row), http.StatusCreated).data["id"]
}

// clerk holds a role of the company's own: an accountant who may also do what
// grants says.
func (f peopleFlow) clerk(grants map[string]string) peopleFlow {
	f.t.Helper()
	clerk, role := f.as("accountant"), uuid.NewString()
	f.exec(`INSERT INTO roles (id, tenant_id, company_id, name, base_role_type, is_system_role) VALUES ($1, $2, $3, 'Clerk ' || $1, 'accountant', false)`, role, f.tenantID, f.companyID)
	for resource, action := range grants {
		f.exec(`INSERT INTO role_permissions (id, tenant_id, role_id, resource, action) VALUES (gen_random_uuid()::text, $1, $2, $3, $4)`, f.tenantID, role, resource, action)
	}
	f.exec(`UPDATE user_roles SET role_id = $1 WHERE member_id = $2`, role, clerk.userID)
	// Signing in puts the role of one's own in the token.
	claims := platformauth.AccessClaims(clerk.userID, f.tenantID, "", "accountant")
	claims.RoleID, claims.BaseRoleType = role, "accountant"
	token, err := platformauth.NewJWTManager("two-servers-on-one-database-test-secret-0123456789", time.Hour).GenerateTokenFromClaims(claims)
	if err != nil {
		f.t.Fatal(err)
	}
	clerk.token = token
	return peopleFlow{clerk}
}

// decide answers the approval request of a record.
func (f peopleFlow) decide(record any, decision string) answer {
	f.t.Helper()
	var request string
	if err := f.pool.QueryRow(f.t.Context(), `SELECT id::text FROM approval_workflows WHERE entity_id = $1 ORDER BY created_at DESC LIMIT 1`, fmt.Sprint(record)).Scan(&request); err != nil {
		f.t.Fatalf("the approval request: %v", err)
	}
	return f.do(f.first, "decideApprovalRequest", map[string]any{"approval_id": request, "decision": decision, "reason": "Looked at it"})
}

// says fails unless the answer is a refusal in these words.
func (f peopleFlow) says(what string, got answer, words string) {
	f.t.Helper()
	if got.status < 400 || got.status > 499 || !strings.Contains(got.message, words) {
		f.t.Fatalf("%s: answered %d %q, want a refusal that says %q\n%s", what, got.status, got.message, words, got.body)
	}
}

func (f peopleFlow) is(what, entity string, id any, status string) map[string]any {
	f.t.Helper()
	row := f.read(entity, id)
	if row["status"] != status {
		f.t.Fatalf("%s is %v, want %s", what, row["status"], status)
	}
	return row
}

// decidedBy is whether a record keeps that a rule of the company's own decided
// on it.
func decidedBy(record map[string]any, key string) bool {
	payload, _ := record["raw_payload"].(map[string]any)
	return strings.Contains(fmt.Sprint(payload["logic_applied"]), key)
}

func (f peopleFlow) requests(record any) int {
	f.t.Helper()
	return f.count("approval_workflows WHERE entity_id = $1", fmt.Sprint(record))
}

func (f peopleFlow) leaveType(name string, days int) any {
	f.t.Helper()
	return f.must("a leave type", f.create(f.first, "LeaveType", map[string]any{"name": name, "days_per_year": days, "is_paid": true}), http.StatusCreated).data["id"]
}

// leave asks for working days of leave from a Sunday two years out, for an
// employee of its own.
func (f peopleFlow) leave(leaveType any, days int) answer {
	f.t.Helper()
	first := time.Date(time.Now().Year()+2, 3, 1, 0, 0, 0, 0, time.UTC)
	for first.Weekday() != time.Sunday {
		first = first.AddDate(0, 0, 1)
	}
	return f.do(f.first, "createLeaveRequest", map[string]any{
		"employee_id": f.employee(nil), "leave_type_id": leaveType, "start_date": first, "end_date": first.AddDate(0, 0, days-1), "reason": "A trip",
	})
}

func (f peopleFlow) leaveRule() {
	const key = "hr.leave.policy"
	admin := peopleFlow{f.as("company_admin")}
	annual := f.leaveType("Annual", 21)

	before := f.must("leave without a rule", f.leave(annual, 4), http.StatusOK).data["id"]
	f.must("approve it", admin.decide(before, "approved"), http.StatusOK)
	f.is("leave approved without a rule", "LeaveRequest", before, "approved")

	waiting := f.must("leave sent before the rule", f.leave(annual, 4), http.StatusOK).data["id"]
	f.put(key, rule{reads: []string{"requested_days"}, answers: []string{"allowed", "reason"}, rows: [][]string{
		{`> 2`, `false`, `"stocktaking"`},
		{``, `true`, `""`},
	}})
	f.says("leave the rule refuses", f.leave(annual, 4), "(stocktaking)")
	f.says("approving what the rule refuses by now", admin.decide(waiting, "approved"), "(stocktaking)")
	f.is("leave the rule refuses at approval", "LeaveRequest", waiting, "pending")
	short := f.must("leave the rule allows", f.leave(annual, 2), http.StatusOK).data["id"]
	f.must("approve it", admin.decide(short, "approved"), http.StatusOK)
	if row := f.is("leave the rule allows", "LeaveRequest", short, "approved"); !decidedBy(row, key) {
		f.t.Fatalf("the leave does not say what decided on it: %v", row["raw_payload"])
	}
	f.turnOff(key)
	f.must("approve the leave that waited, after the rule", admin.decide(waiting, "approved"), http.StatusOK)

	few := f.leaveType("Moving house", 2)
	f.says("more leave than there is", f.leave(few, 4), "insufficient")
	f.put(key, rule{reads: []string{"requested_days"}, answers: []string{"allowed", "deduct_pay"}, rows: [][]string{
		{`> balance_available`, `true`, `true`},
		{``, `true`, `false`},
	}})
	unpaid := f.must("more leave than there is, which the rule allows unpaid", f.leave(few, 4), http.StatusOK).data["id"]
	f.must("approve it", admin.decide(unpaid, "approved"), http.StatusOK)
	row := f.is("leave over the balance", "LeaveRequest", unpaid, "approved")
	if payload, _ := row["raw_payload"].(map[string]any); payload["deduct_pay"] != true {
		f.t.Fatalf("the days are not deducted from pay: %v", row["raw_payload"])
	}
	f.turnOff(key)
	f.says("more leave than there is, after the rule", f.leave(few, 4), "insufficient")
}

func (f peopleFlow) leaveApproval() {
	const key = "approval.route"
	annual := f.leaveType("Yearly", 21)
	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"leave_request"`, `> 3`, `false`, `"supervisor"`},
		{`"leave_request"`, ``, `true`, `""`},
		{``, ``, `false`, `"company_admin"`},
	}})
	short := f.must("leave the rule asks nobody about", f.leave(annual, 2), http.StatusOK).data["id"]
	if row := f.is("leave the rule asks nobody about", "LeaveRequest", short, "approved"); f.requests(short) != 0 || !decidedBy(row, key) {
		f.t.Fatalf("%d requests, decided by %v", f.requests(short), row["raw_payload"])
	}
	long := f.must("leave the rule sends to a supervisor", f.leave(annual, 4), http.StatusOK).data["id"]
	f.says("approving around the approver the rule wants", f.do(f.first, "approveLeaveRequest", map[string]any{"id": long}), "is waiting for approval")
	if got := (peopleFlow{f.as("inventory_manager")}).decide(long, "approved"); got.status < 400 {
		f.t.Fatalf("a role the rule does not name decided: %s", got.body)
	}
	f.must("the supervisor decides", (peopleFlow{f.as("supervisor")}).decide(long, "approved"), http.StatusOK)
	f.is("leave a supervisor approved", "LeaveRequest", long, "approved")

	f.turnOff(key)
	usual := f.must("leave after the rule", f.leave(annual, 2), http.StatusOK).data["id"]
	f.is("leave after the rule", "LeaveRequest", usual, "pending")
	if f.requests(usual) != 1 {
		f.t.Fatalf("%d requests after the rule, want HR's own chain", f.requests(usual))
	}
}

// sheet is a timesheet of 14 to 20 June 2026, a week from Sunday to Saturday
// with a public holiday on Wednesday the 17th, and the hours of its days.
func (f peopleFlow) sheet(employee any, hours map[string]float64) any {
	f.t.Helper()
	id := f.must("a timesheet", f.create(f.first, "Timesheet", map[string]any{
		"name": "Week 25", "employee_id": employee, "period_start": "2026-06-14", "period_end": "2026-06-20",
	}), http.StatusCreated).data["id"]
	for _, day := range slices.Sorted(maps.Keys(hours)) {
		f.must("the hours of "+day, f.create(f.first, "TimesheetEntry", map[string]any{"timesheet_id": id, "work_date": day, "hours": hours[day]}), http.StatusCreated)
	}
	return id
}

func (f peopleFlow) send(sheet any) answer {
	f.t.Helper()
	return f.do(f.first, "submitTimesheet", map[string]any{"id": sheet})
}

func (f peopleFlow) pays(employee any) float64 {
	f.t.Helper()
	run := f.must("run payroll", f.do(f.first, "processPayroll", map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"}), http.StatusOK).data["payroll_run_id"]
	var gross float64
	if err := f.pool.QueryRow(f.t.Context(), `SELECT gross_pay::float8 FROM payslips WHERE payroll_run_id = $1 AND employee_id = $2`, run, employee).Scan(&gross); err != nil {
		f.t.Fatalf("the payslip: %v", err)
	}
	f.must("cancel the run", f.do(f.first, "cancelPayrollRun", map[string]any{"payroll_run_id": run}), http.StatusOK)
	return gross
}

func (f peopleFlow) overtimeRule() {
	const key = "timesheets.overtime_policy"
	reviewer := f.as("company_admin")
	hourly := map[string]any{"salary_type": "hourly", "hourly_rate": 10, "salary": 0}
	week := map[string]float64{"2026-06-15": 10, "2026-06-17": 5, "2026-06-19": 4, "2026-06-20": 6}
	kept := func(row map[string]any) map[string]any {
		payload, _ := row["raw_payload"].(map[string]any)
		policy, _ := payload["overtime_policy"].(map[string]any)
		return policy
	}
	// as it was: a reviewer decides, and the settings of HR say what is paid,
	// whatever the built-in rule says of holidays, days off and long days.
	usual := func(what string) {
		f.t.Helper()
		worker := f.employee(hourly)
		sheet := f.sheet(worker, week)
		f.must(what, f.send(sheet), http.StatusOK)
		if policy := kept(f.is(what, "Timesheet", sheet, "submitted")); policy != nil || f.requests(sheet) != 0 {
			f.t.Fatalf("%s: decided %v, %d requests", what, policy, f.requests(sheet))
		}
		f.must(what+", approved", reviewer.do(f.first, "approveTimesheet", map[string]any{"id": sheet}), http.StatusOK)
		if gross := f.pays(worker); gross != 260 {
			f.t.Fatalf("%s: payroll pays %v, want 25 hours at 10 and half as much again for the two over 8", what, gross)
		}
	}
	usual("a timesheet without a rule")

	f.put(key, rule{
		reads:   []string{"is_holiday", "is_weekend", "daily_hours", "hours_in_week", "worker_role"},
		answers: []string{"allowed", "overtime_threshold_hours", "overtime_multiplier", "requires_approval", "reason"},
		rows: [][]string{
			{``, ``, `> 11`, ``, ``, `false`, `0`, `1`, `false`, `"nobody works that long"`},
			{`true`, ``, ``, ``, ``, `true`, `0`, `2`, `true`, `"holiday_work"`},
			{``, `true`, ``, ``, ``, `true`, `0`, `1.5`, `false`, `""`},
			{``, ``, ``, `25`, `"cashier"`, `true`, `8`, `1.25`, `false`, `""`},
			{``, ``, ``, ``, ``, `true`, `40`, `1`, `false`, `""`},
		},
	})
	cashier := f.as("cashier")
	worker := f.employee(hourly)
	f.exec(`UPDATE employees SET user_id = $1 WHERE id = $2`, cashier.userID, worker)
	sheet := f.sheet(worker, week)
	f.must("a timesheet under the rule", f.send(sheet), http.StatusOK)
	policy := kept(f.is("a timesheet with work on a holiday", "Timesheet", sheet, "submitted"))
	days, _ := policy["days"].(map[string]any)
	for day, want := range map[string]string{"2026-06-15": "8 1.25", "2026-06-17": "0 2", "2026-06-19": "0 1.5", "2026-06-20": "0 1.5"} {
		limit, _ := days[day].(map[string]any)
		if got := fmt.Sprint(limit["overtime_threshold_hours"], limit["overtime_multiplier"]); got != want {
			f.t.Errorf("%s: overtime %s, want %s (%v)", day, got, want, policy)
		}
	}
	f.says("approving around the approver the rule wants", reviewer.do(f.first, "approveTimesheet", map[string]any{"id": sheet}), "is waiting for approval")
	supervisor := peopleFlow{f.as("supervisor")}
	f.must("a supervisor approves the holiday", supervisor.decide(sheet, "approved"), http.StatusOK)
	f.is("a timesheet a supervisor approved", "Timesheet", sheet, "approved")
	// 8 h and 2 at 1.25, 5 at 2, and 10 h of days off at 1.5.
	if gross := f.pays(worker); gross != 80+25+100+150 {
		f.t.Fatalf("payroll pays %v, want each day as the rule decided it", gross)
	}
	long := f.sheet(f.employee(hourly), map[string]float64{"2026-06-15": 8, "2026-06-16": 12})
	f.says("a day the rule does not allow", f.send(long), "the hours of 2026-06-16 (nobody works that long)")
	f.is("a timesheet the rule refuses", "Timesheet", long, "draft")
	returned := f.sheet(f.employee(hourly), map[string]float64{"2026-06-17": 5})
	f.must("a timesheet that comes back", f.send(returned), http.StatusOK)
	f.must("it comes back", supervisor.decide(returned, "rejected"), http.StatusOK)
	f.must("a day more", f.create(f.first, "TimesheetEntry", map[string]any{"timesheet_id": returned, "work_date": "2026-06-19", "hours": 4}), http.StatusCreated)
	f.must("send it again", f.send(returned), http.StatusOK)
	if days, _ := kept(f.is("a timesheet sent again", "Timesheet", returned, "submitted"))["days"].(map[string]any); days["2026-06-17"] == nil || days["2026-06-19"] == nil {
		f.t.Fatalf("the day that was added is not decided: %v", days)
	}

	f.turnOff(key)
	usual("a timesheet after the rule")
	f.must("it comes back once more", supervisor.decide(returned, "rejected"), http.StatusOK)
	f.must("send it after the rule", f.send(returned), http.StatusOK)
	if policy := kept(f.is("a timesheet sent after the rule", "Timesheet", returned, "submitted")); policy != nil {
		f.t.Fatalf("payroll would still follow the rule that is off: %v", policy)
	}
}

func (f peopleFlow) timesheetApproval() {
	const key = "approval.route"
	f.put(key, rule{reads: []string{"entity_type", "amount"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"timesheet"`, `> 15`, `false`, `"supervisor"`},
		{`"timesheet"`, ``, `true`, `""`},
		{``, ``, `false`, `"company_admin"`},
	}})
	long := f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 9, "2026-06-16": 9})
	f.must("hours the rule sends to a supervisor", f.send(long), http.StatusOK)
	f.is("hours the rule sends to a supervisor", "Timesheet", long, "submitted")
	if got := (peopleFlow{f.as("inventory_manager")}).decide(long, "approved"); got.status < 400 {
		f.t.Fatalf("a role the rule does not name decided: %s", got.body)
	}
	f.must("the supervisor decides", (peopleFlow{f.as("supervisor")}).decide(long, "approved"), http.StatusOK)
	f.is("hours a supervisor approved", "Timesheet", long, "approved")
	short := f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 9})
	f.must("hours the rule asks nobody about", f.send(short), http.StatusOK)
	if row := f.is("hours the rule asks nobody about", "Timesheet", short, "approved"); f.requests(short) != 0 || !decidedBy(row, key) {
		f.t.Fatalf("%d requests, decided by %v", f.requests(short), row["raw_payload"])
	}

	f.turnOff(key)
	usual := f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 9, "2026-06-16": 9})
	f.must("hours after the rule", f.send(usual), http.StatusOK)
	f.is("hours after the rule", "Timesheet", usual, "submitted")
	if f.requests(usual) != 0 {
		f.t.Fatalf("%d requests after the rule, want a reviewer to decide", f.requests(usual))
	}
}

func (f peopleFlow) payrollApproval() {
	const key = "approval.route"
	f.employee(nil)
	clerk := f.clerk(map[string]string{"payrollrun": "approve"})
	run := func(month string) any {
		f.t.Helper()
		return f.must("run payroll", f.do(f.first, "processPayroll", map[string]any{"period_start": month + "-01", "period_end": month + "-28", "pay_date": month + "-28"}), http.StatusOK).data["payroll_run_id"]
	}
	approve := func(who peopleFlow, run any) answer {
		f.t.Helper()
		return who.do(f.first, "approvePayrollRun", map[string]any{"payroll_run_id": run})
	}
	january := run("2026-01")
	f.must("the clerk approves a run without a rule", approve(clerk, january), http.StatusOK)

	f.put(key, rule{reads: []string{"entity_type"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{
		{`"payroll_run"`, `false`, `"supervisor"`},
		{``, `false`, `"company_admin"`},
	}})
	february := run("2026-02")
	refused := approve(clerk, february)
	f.says("the clerk approves a run the rule sends to somebody else", refused, "a supervisor or company admin")
	if refused.details["rule"] != key || refused.details["rule_title"] == "" {
		f.t.Errorf("the refusal leads to %v, want %s", refused.details, key)
	}
	f.is("a run the rule sends to somebody else", "PayrollRun", february, "calculated")
	f.must("ask for its approval", f.do(f.first, "submitPayrollRun", map[string]any{"payroll_run_id": february}), http.StatusOK)
	f.must("the supervisor decides", (peopleFlow{f.as("supervisor")}).decide(february, "approved"), http.StatusOK)
	f.is("a run a supervisor approved", "PayrollRun", february, "approved")
	march := run("2026-03")
	f.must("the administrator approves one directly", approve(peopleFlow{f.as("company_admin")}, march), http.StatusOK)

	f.turnOff(key)
	f.must("the clerk approves a run after the rule", approve(clerk, run("2026-04")), http.StatusOK)
}

func (f peopleFlow) rosterRule() {
	const key = "scheduling.roster_policy"
	schedule := func() any {
		f.t.Helper()
		return f.must("a schedule", f.create(f.first, "Schedule", map[string]any{
			"name": "Week " + uuid.NewString()[:8], "start_date": "2031-03-03", "end_date": "2031-03-09", "timezone": "UTC",
		}), http.StatusCreated).data["id"]
	}
	shift := func(schedule, employee any, day int) answer {
		f.t.Helper()
		start := time.Date(2031, 3, day, 8, 0, 0, 0, time.UTC)
		return f.create(f.first, "Shift", map[string]any{"schedule_id": schedule, "employee_id": employee, "shift_start": start, "shift_end": start.Add(10 * time.Hour)})
	}
	// week plans five days of ten hours.
	week := func() any {
		f.t.Helper()
		planned, employee := schedule(), f.employee(nil)
		for day := 3; day <= 7; day++ {
			f.must("a shift without a rule", shift(planned, employee, day), http.StatusCreated)
		}
		return planned
	}
	publish := func(schedule any) answer {
		f.t.Helper()
		return f.do(f.first, "publishSchedule", map[string]any{"id": schedule})
	}
	f.must("publish 50 hours without a rule", publish(week()), http.StatusOK)

	drafted := week()
	f.put(key, rule{reads: []string{"employee_role"}, answers: []string{"max_weekly_hours"}, rows: [][]string{{``, `40`}}})
	f.says("publish 50 hours under the rule", publish(drafted), "50 hours in the week of 2031-03-03; the limit is 40")
	f.is("a schedule the rule refuses", "Schedule", drafted, "draft")
	planned, employee := schedule(), f.employee(nil)
	for day := 3; day <= 6; day++ {
		f.must("a shift within the limit", shift(planned, employee, day), http.StatusCreated)
	}
	f.says("a shift past the limit", shift(planned, employee, 7), "the limit is 40")
	f.must("publish 40 hours under the rule", publish(planned), http.StatusOK)

	f.turnOff(key)
	f.must("publish 50 hours after the rule", publish(drafted), http.StatusOK)
}

// invoiced issues an invoice of 200 the seller sold.
func (f peopleFlow) invoiced(seller any) any {
	f.t.Helper()
	service := f.must("a service", f.create(f.first, "Product", map[string]any{
		"name": "Repair " + uuid.NewString()[:8], "sku": "P-" + uuid.NewString()[:8], "price": 200, "product_type": "service", "track_inventory": false,
	}), http.StatusCreated).data["id"]
	client := f.must("a customer", f.create(f.first, "Customer", map[string]any{"full_name": "Client " + uuid.NewString()[:8]}), http.StatusCreated).data["id"]
	return f.must("an invoice", f.create(f.first, "Invoice", map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": client, "sales_rep_id": seller,
		"items": []any{map[string]any{"product_id": service, "quantity": 1, "unit_price": 200}},
	}), http.StatusCreated).data["id"]
}

// sold issues an invoice and waits for its commission.
func (f peopleFlow) sold(seller any) any {
	f.t.Helper()
	invoice := f.invoiced(seller)
	f.soon("the invoice earns its commission", func() bool {
		return f.count("commission_entries WHERE invoice_id = $1", invoice) == 1
	})
	return invoice
}

// earned is what the live commission entries of an invoice come to.
func (f peopleFlow) earned(invoice any) float64 {
	f.t.Helper()
	var amount float64
	if err := f.pool.QueryRow(f.t.Context(), `SELECT COALESCE(sum(commission_amount), 0)::float8 FROM commission_entries WHERE invoice_id = $1 AND status <> 'voided'`, invoice).Scan(&amount); err != nil {
		f.t.Fatal(err)
	}
	return amount
}

func (f peopleFlow) commissionRule() {
	const key = "commissions.calculate"
	seller := f.employee(nil)
	earns := func(what, channel string, want float64) {
		f.t.Helper()
		got := f.must(what, f.do(f.first, "calculateCommission", map[string]any{"employee_id": seller, "sale_total": 200, "sales_channel": channel}), http.StatusOK).data
		if got["commission_amount"] != want {
			f.t.Fatalf("%s earns %v, want %v: %v", what, got["commission_amount"], want, got)
		}
	}
	earns("an invoice without a table", "invoice", 20)
	f.put(key, rule{reads: []string{"sales_channel", "commission_type"}, answers: []string{"commission_amount", "tier"}, rows: [][]string{
		{`"invoice"`, `"percentage"`, `33`, `"trade"`},
		{`"pos"`, `"percentage"`, `sale_total * 0.05`, `"till"`},
	}})
	earns("an invoice under the table", "invoice", 33)
	earns("a till sale under the table", "pos", 10)
	invoice := f.sold(seller)
	if f.earned(invoice) != 33 || f.count("commission_entries WHERE invoice_id = $1 AND logic_tier = 'trade'", invoice) != 1 {
		f.t.Fatalf("the invoice earned %v", f.earned(invoice))
	}
	f.turnOff(key)
	earns("an invoice after the table", "invoice", 20)
}

func (f peopleFlow) clawbackRule() {
	const key = "commissions.clawback_policy"
	seller := f.employee(nil)
	cancel := func(what string, want float64) any {
		f.t.Helper()
		invoice := f.sold(seller)
		if f.earned(invoice) != 20 {
			f.t.Fatalf("%s: the invoice earned %v", what, f.earned(invoice))
		}
		f.must(what, f.edit(f.first, "Invoice", invoice, map[string]any{"status": "cancelled", "void_reason": "a mistake"}), http.StatusOK)
		f.soon(what+" leaves the commission it should", func() bool { return f.earned(invoice) == want })
		return invoice
	}
	cancel("an invoice cancelled without a rule", 0)
	f.put(key, rule{reads: []string{"cause", "returned_value"}, answers: []string{"clawback_pct", "reason"}, rows: [][]string{
		{`"invoice_cancelled"`, `>= 200`, `25`, `"shared with the seller"`},
		{``, ``, `100`, `""`},
	}})
	cancel("an invoice cancelled under the rule", 15)
	f.turnOff(key)
	cancel("an invoice cancelled after the rule", 0)
}

// tipped is an employee with one unpaid tip, left on a sale.
func (f peopleFlow) tipped(tip, sale float64) any {
	f.t.Helper()
	employee, register, id := f.employee(nil), uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Till ' || $1)`, register, f.tenantID, f.companyID)
	f.exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, cashier_id, subtotal, total, currency, status) VALUES ($1, $2, $3, $4, $5, $6, $6, 'USD', 'completed')`,
		id, f.tenantID, f.companyID, register, employee, sale)
	f.exec(`INSERT INTO tip_entries (id, tenant_id, company_id, sale_id, employee_id, amount, currency, payment_method, tip_date, status)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, 'USD', 'card', '2026-06-10', 'unpaid')`, f.tenantID, f.companyID, id, employee, tip)
	return employee
}

func (f peopleFlow) tipRule() {
	const key = "tips.guard_policy"
	clerk := f.clerk(map[string]string{"tipentry": "edit"})
	pay := func(who peopleFlow, employee any) answer {
		f.t.Helper()
		return who.do(f.first, "payoutTips", map[string]any{"employee_id": employee, "up_to": "2026-06-30", "method": "bank", "idempotency_key": uuid.NewString()})
	}
	f.must("the clerk pays out a large share without a rule", pay(clerk, f.tipped(50, 100)), http.StatusOK)

	f.put(key, rule{reads: []string{"operation", "payout_amount", "tip_pct"}, answers: []string{"allowed", "requires_approval", "reason"}, rows: [][]string{
		{`"payout"`, `> 100`, ``, `false`, `false`, `"too_large"`},
		{`"payout"`, ``, `> 40`, `true`, `true`, `"a large share"`},
		{``, ``, ``, `true`, `false`, `""`},
	}})
	f.must("the clerk pays out a usual tip", pay(clerk, f.tipped(10, 100)), http.StatusOK)
	f.says("a payout the rule blocks", pay(f, f.tipped(150, 1000)), "(too large)")
	large := f.tipped(50, 100)
	f.says("the clerk pays out a large share", pay(clerk, large), "needs a manager's approval (a large share)")
	f.must("a manager pays it out", pay(peopleFlow{f.as("manager")}, large), http.StatusOK)

	f.turnOff(key)
	f.must("the clerk pays out a large share after the rule", pay(clerk, f.tipped(50, 100)), http.StatusOK)
}
