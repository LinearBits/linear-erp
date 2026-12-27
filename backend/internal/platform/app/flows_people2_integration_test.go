//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// What happens to the people of a company and to their money is told to its
// workflows once, with the record as it is then, and a rule of its own can
// refuse it: then nothing of it stays. What only follows from a change that was
// let through, or has happened outside, is told, and no rule stops it.
func TestFlowsPeopleRecords(t *testing.T) {
	f := staffFlow{newPeopleFlow(t)}
	t.Run("a payroll run", func(t *testing.T) { f.in(t).payroll() })
	t.Run("a run that is undone", func(t *testing.T) { f.in(t).undone() })
	t.Run("a staff loan", func(t *testing.T) { f.in(t).loans() })
	t.Run("pay items", func(t *testing.T) { f.in(t).payItems() })
	t.Run("a final settlement", func(t *testing.T) { f.in(t).settlement() })
	t.Run("leave and attendance", func(t *testing.T) { f.in(t).leaveAndHours() })
	t.Run("a roster", func(t *testing.T) { f.in(t).roster() })
	t.Run("reviews, courses and benefits", func(t *testing.T) { f.in(t).talent() })
	t.Run("an applicant", func(t *testing.T) { f.in(t).applicant() })
	t.Run("commission", func(t *testing.T) { f.in(t).commission() })
	t.Run("tips", func(t *testing.T) { f.in(t).tips() })
	t.Run("the night of a last day", func(t *testing.T) { f.in(t).lastDay() })
	t.Run("a raise from a day on", func(t *testing.T) { f.in(t).raises() })
	t.Run("steps of a workflow", func(t *testing.T) { f.in(t).steps() })
	t.Run("rules on what people do", func(t *testing.T) { f.in(t).actions() })
	t.Run("a refusal names its rule", func(t *testing.T) { f.in(t).named() })
}

type staffFlow struct{ peopleFlow }

func (f staffFlow) in(t *testing.T) staffFlow { return staffFlow{f.peopleFlow.in(t)} }

func (f staffFlow) platform() platformFlow { return platformFlow{f.flowCompany} }

// deed is something somebody does to a record that a module writes itself.
type deed struct {
	what string
	// rule is the rule of the company that is asked, and refuses what when
	// describes. A deed nobody asks about has none.
	rule string
	when map[string]string
	do   func() answer
	// record is what changes; for one that is made, made finds it afterwards.
	entity string
	record any
	made   func(answer) any
	// told is what the workflows hear of it, holds what they read there last.
	told  []string
	holds map[string]any
}

const ownerSaysNo = "The owner says no."

// judge does a deed under the rule that refuses it, which leaves nothing
// behind, and then without the rule. It returns the record.
func (f staffFlow) judge(d deed) any {
	f.t.Helper()
	if d.rule != "" {
		before := f.state()
		f.platform().refuseWhen(d.rule, ownerSaysNo, d.when)
		f.refused(d.what+", which the rule refuses", d.do(), d.rule, ownerSaysNo)
		for table, was := range f.state() {
			if before[table] != was {
				f.t.Fatalf("%s: refused, it still changed %s", d.what, table)
			}
		}
		f.turnOff(d.rule)
	}
	earlier := 0
	if d.record != nil {
		told, _ := f.platform().news(d.record)
		earlier = len(told)
	}
	got := f.must(d.what, d.do(), http.StatusOK, http.StatusCreated)
	record := d.record
	if record == nil {
		record = d.made(got)
	}
	told, payloads := f.platform().news(record)
	if len(told) < earlier || !slices.Equal(told[earlier:], d.told) {
		f.t.Fatalf("%s: the workflows were told %q after %d, want %q", d.what, told, earlier, d.told)
	}
	payload := payloads[len(payloads)-1]
	for name, want := range d.holds {
		if !alike(want, payload[name]) {
			f.t.Errorf("%s: the workflows read %v as its %s, want %v", d.what, payload[name], name, want)
		}
	}
	for name, stored := range f.read(d.entity, record) {
		if stored != nil && !alike(stored, payload[name]) {
			f.t.Errorf("%s: the workflows read %v as its %s, and it is %v", d.what, payload[name], name, stored)
		}
	}
	return record
}

// alike compares two values as JSON; an amount or a time may be written in two
// ways.
func alike(a, b any) bool {
	if x, number := conv.AsFloat64(a); number {
		y, also := conv.AsFloat64(b)
		return also && x == y
	}
	if at := conv.ToTime(a); !at.IsZero() {
		// Postgres timestamptz stores microseconds; Go on Linux emits nanoseconds.
		return at.Truncate(time.Microsecond).Equal(conv.ToTime(b).Truncate(time.Microsecond))
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// state is what the company's records about its people hold, by table, and how
// much was told, once the work behind the requests is done.
func (f staffFlow) state() map[string]string {
	f.t.Helper()
	f.quiet()
	out := map[string]string{"event_outbox": fmt.Sprint(f.count(`event_outbox WHERE tenant_id = $1`, f.tenantID))}
	for _, table := range []string{
		"approval_workflows", "attendance", "benefit_enrollments", "commission_entries", "employee_changes", "employee_loan_entries", "employee_loans",
		"employees", "final_settlement_lines", "final_settlements", "job_applications", "journals", "leave_balance_adjustments", "leave_balances",
		"leave_requests", "payroll_liabilities", "payroll_pay_items", "payroll_payments", "payroll_remittances", "payroll_runs", "payslips",
		"performance_reviews", "schedules", "shifts", "timesheet_entries", "timesheets", "tip_entries", "training_enrollments", "transaction_ledgers",
	} {
		out[table] = f.platform().text(`SELECT md5(COALESCE(string_agg(r::text, '|' ORDER BY r::text), '')) FROM `+table+` r WHERE r.tenant_id = $1`, f.tenantID)
	}
	return out
}

// quiet waits until everything that was told has been heard.
func (f staffFlow) quiet() {
	f.t.Helper()
	f.soon("the work behind the requests is done", func() bool {
		return f.count(`event_outbox WHERE tenant_id = $1 AND delivered_at IS NULL`, f.tenantID) == 0
	})
}

// calls is a call of a function that can be made again.
func (f staffFlow) calls(function string, payload map[string]any) func() answer {
	return func() answer {
		f.t.Helper()
		return f.do(f.first, function, payload)
	}
}

// whatever refuses every change of these records for as long as during runs.
func (f staffFlow) whatever(rules map[string]map[string]string, during func()) {
	f.t.Helper()
	for key, when := range rules {
		f.platform().refuseWhen(key, ownerSaysNo, when)
	}
	during()
	for key := range rules {
		f.turnOff(key)
	}
}

// under finds a record in an answer.
func under(field string) func(answer) any { return func(got answer) any { return got.data[field] } }

func becomes(status string) map[string]string {
	return map[string]string{"new_status": fmt.Sprintf("%q", status)}
}

func cell(value any) string { return fmt.Sprintf("%q", fmt.Sprint(value)) }

// one is the id of the company's only record that a condition describes.
func (f staffFlow) one(from string, args ...any) string {
	f.t.Helper()
	return f.platform().text(`SELECT id::text FROM `+from, args...)
}

// month is a payroll run that pays everybody the month from first.
func month(first time.Time) map[string]any {
	last := first.AddDate(0, 1, -1).Format(time.DateOnly)
	return map[string]any{"period_start": first.Format(time.DateOnly), "period_end": last, "pay_date": last}
}

func in2026(m time.Month) map[string]any { return month(time.Date(2026, m, 1, 0, 0, 0, 0, time.UTC)) }

// approved runs payroll and has somebody else approve it.
func (f staffFlow) approved(period map[string]any, approver *flowCompany) any {
	f.t.Helper()
	run := f.must("run payroll", f.do(f.first, "processPayroll", period), http.StatusOK).data["payroll_run_id"]
	f.must("approve the run", approver.do(f.first, "approvePayrollRun", map[string]any{"payroll_run_id": run}), http.StatusOK)
	return run
}

func (f staffFlow) slip(run, employee any) string {
	f.t.Helper()
	return f.one(`payslips WHERE payroll_run_id = $1 AND employee_id = $2`, run, employee)
}

func (f staffFlow) payroll() {
	f.exec(`UPDATE payroll_tax_brackets SET rate = 10 WHERE tenant_id = $1`, f.tenantID)
	defer f.exec(`UPDATE payroll_tax_brackets SET rate = 0 WHERE tenant_id = $1`, f.tenantID)
	ana, ben, cem := f.employee(nil), f.employee(nil), f.employee(nil)

	// That a run failed is so, whatever a rule says of it.
	f.whatever(map[string]map[string]string{"record.payslip.create": {"employee_id": cell(ben)}, "record.payrollrun.status": becomes("error")}, func() {
		broken := f.must("a run with a payslip the rule refuses", f.do(f.first, "processPayroll", in2026(time.January)), http.StatusOK).data["payroll_run_id"]
		if row := f.is("it", "PayrollRun", broken, "error"); !strings.Contains(fmt.Sprint(row["notes"]), ownerSaysNo) {
			f.t.Fatalf("the run does not say why it failed: %v", row["notes"])
		}
		if n := f.count(`payslips WHERE payroll_run_id = $1`, broken); n != 0 {
			f.t.Fatalf("%d payslips stayed", n)
		}
		f.platform().heard("a run that failed", broken, "payroll_run.created", "PayrollRun status_changed to error")
	})

	run := f.judge(deed{
		what: "a payroll run", rule: "record.payrollrun.create", when: map[string]string{"period_start": `"2026-01-01"`},
		do:     f.calls("processPayroll", in2026(time.January)),
		entity: "PayrollRun", made: under("payroll_run_id"),
		told: []string{"payroll_run.created", "payroll_run.calculated to calculated"}, holds: map[string]any{"employee_count": 3, "total_gross": 3000, "total_net": 2700},
	})
	about := map[string]any{"payroll_run_id": run}
	step := func(d deed) {
		f.t.Helper()
		d.entity, d.record = "PayrollRun", run
		f.judge(d)
	}
	step(deed{what: "a run sent for approval", do: f.calls("submitPayrollRun", about), told: []string{"payroll_run.submitted"}})
	approver := peopleFlow{f.as("company_admin")}
	approve := func() answer { f.t.Helper(); return approver.decide(run, "approved") }
	f.whatever(map[string]map[string]string{"record.payslip.status": {"new_status": `"finalized"`, "employee_id": cell(ben)}}, func() {
		f.refused("approving a payslip the rule refuses", approve(), "record.payslip.status", ownerSaysNo)
	})
	step(deed{
		what: "a run that is approved", rule: "record.payrollrun.status", when: becomes("approved"), do: approve,
		told: []string{"payroll_run.approved to approved"}, holds: map[string]any{"approved_by": approver.userID},
	})

	slips := map[any]string{ana: f.slip(run, ana), ben: f.slip(run, ben), cem: f.slip(run, cem)}
	pay := func(employee any) map[string]any {
		return map[string]any{"payroll_run_id": run, "payment_id": uuid.NewString(), "payslip_ids": []string{slips[employee]}, "payment_date": "2026-02-01"}
	}
	first := pay(ana)
	f.whatever(map[string]map[string]string{"record.payslip.status": becomes("paid")}, func() {
		f.refused("paying a payslip the rule refuses", f.do(f.first, "payPayrollRun", first), "record.payslip.status", ownerSaysNo)
	})
	paid := f.judge(deed{
		what: "a payment", rule: "record.payrollpayment.create", when: map[string]string{"amount": `> 800`},
		do: f.calls("payPayrollRun", first), entity: "PayrollPayment", made: under("payment_id"),
		told: []string{"PayrollPayment created"}, holds: map[string]any{"amount": 900, "kind": "payment", "payslip_count": 1},
	})
	if paid != first["payment_id"] {
		f.t.Fatalf("the payment is %v", paid)
	}
	step(deed{what: "a second payment of a part", do: f.calls("payPayrollRun", pay(ben)), told: []string{"PayrollRun updated"}, holds: map[string]any{"status": "partially_paid"}})
	step(deed{what: "the last payment", rule: "record.payrollrun.status", when: becomes("paid"), do: f.calls("payPayrollRun", pay(cem)), told: []string{"payroll_run.paid to paid"}})

	// The bank sent this back: it is so, whatever a rule says.
	f.whatever(map[string]map[string]string{
		"record.payrollpayment.create": {"kind": `"return"`}, "record.payslip.status": becomes("finalized"), "record.payrollrun.status": becomes("partially_paid"),
	}, func() {
		step(deed{
			what: "a payment that came back",
			do:   f.calls("markPayslipPaymentFailed", map[string]any{"payslip_id": slips[ana], "return_id": uuid.NewString(), "reason": "Account closed", "return_date": "2026-02-02"}),
			told: []string{"PayrollRun status_changed to partially_paid"},
		})
	})
	f.platform().heard("a payslip whose payment came back", slips[ana], "Payslip created", "payslip.finalized to finalized", "payslip.paid to paid", "Payslip status_changed to finalized")
	f.platform().heard("a payslip that was paid", slips[cem], "Payslip created", "payslip.finalized to finalized", "payslip.paid to paid")
	f.platform().heard("the run", run, "payroll_run.created", "payroll_run.calculated to calculated", "payroll_run.submitted", "payroll_run.approved to approved",
		"PayrollRun status_changed to partially_paid", "PayrollRun updated", "payroll_run.paid to paid", "PayrollRun status_changed to partially_paid")

	bank := f.one(`chart_of_accounts WHERE company_id = $1 AND account_code = '1010'`, f.companyID)
	f.judge(deed{
		what: "tax that is paid over", rule: "record.payrollremittance.create", when: map[string]string{"liability": `"income_tax"`},
		do: f.calls("remitPayrollLiability", map[string]any{
			"remittance_id": uuid.NewString(), "liability": "income_tax", "amount": 120, "payment_account_id": bank, "payment_date": "2026-02-10", "reference": "TAX-1",
		}),
		entity: "PayrollRemittance", made: under("remittance_id"),
		told: []string{"PayrollRemittance created"}, holds: map[string]any{"amount": 120},
	})
	owed := f.one(`payroll_liabilities WHERE company_id = $1 AND liability = 'income_tax'`, f.companyID)
	if left := f.platform().heard("the tax owed", owed, "PayrollLiability created", "PayrollLiability updated", "PayrollLiability updated"); !alike(180, left["outstanding"]) {
		f.t.Fatalf("the workflows read that %v is owed", left["outstanding"])
	}
}

func (f staffFlow) undone() {
	ana := f.employee(nil)
	approver := f.as("company_admin")
	process := func(m time.Month) any {
		f.t.Helper()
		return f.must("run payroll", f.do(f.first, "processPayroll", in2026(m)), http.StatusOK).data["payroll_run_id"]
	}
	february := process(time.February)
	about := map[string]any{"payroll_run_id": february, "accrual_date": "2026-02-27"}
	f.judge(deed{
		what: "a run booked on another day", do: func() answer { return approver.do(f.first, "changePayrollBookingDate", about) },
		entity: "PayrollRun", record: february, told: []string{"PayrollRun updated"}, holds: map[string]any{"status": "calculated"},
	})
	f.must("approve it", approver.do(f.first, "approvePayrollRun", map[string]any{"payroll_run_id": february}), http.StatusOK)
	slip := f.slip(february, ana)
	reverse := func() answer {
		return approver.do(f.first, "reversePayrollRun", map[string]any{"payroll_run_id": february, "reason": "Wrong hours"})
	}
	f.whatever(map[string]map[string]string{"record.payslip.status": {"new_status": `"cancelled"`, "employee_id": cell(ana)}}, func() {
		f.refused("undoing a payslip the rule keeps", reverse(), "record.payslip.status", ownerSaysNo)
	})
	f.judge(deed{
		what: "a run that is reversed", rule: "record.payrollrun.status", when: map[string]string{"old_status": `"approved"`}, do: reverse,
		entity: "PayrollRun", record: february, told: []string{"payroll_run.reversed to cancelled"},
	})
	f.platform().heard("the payslip of a reversed run", slip, "Payslip created", "payslip.finalized to finalized", "Payslip status_changed to cancelled")

	march := process(time.March)
	slip = f.slip(march, ana)
	f.judge(deed{
		what: "a run that is cancelled", rule: "record.payrollrun.status", when: becomes("cancelled"),
		do:     f.calls("cancelPayrollRun", map[string]any{"payroll_run_id": march}),
		entity: "PayrollRun", record: march, told: []string{"payroll_run.cancelled to cancelled"},
	})
	f.platform().heard("the payslip of a cancelled run", slip, "Payslip created", "Payslip status_changed to cancelled")
}

func (f staffFlow) loans() {
	f.must("let people ask for a loan", f.do(f.first, "updateHRSettings", map[string]any{"staff_loan_requests": true}), http.StatusOK)
	asker, approver := f.as("cashier"), f.as("company_admin")
	employee := f.employee(nil)
	f.exec(`UPDATE employees SET user_id = $1 WHERE id = $2`, asker.userID, employee)
	due := time.Date(time.Now().Year()+1, 1, 31, 0, 0, 0, 0, time.UTC)

	request := map[string]any{"request_id": uuid.NewString(), "kind": "loan", "principal": 600, "installment_amount": 200, "first_deduction_date": due.Format(time.DateOnly), "reason": "A new roof"}
	loan := f.judge(deed{
		what: "a loan somebody asks for", rule: "record.employeeloan.create", when: map[string]string{"principal": `> 500`},
		do:     func() answer { return asker.do(f.first, "requestMyLoan", request) },
		entity: "EmployeeLoan", made: under("id"), told: []string{"EmployeeLoan created"}, holds: map[string]any{"status": "requested", "employee_id": employee},
	})
	about := map[string]any{"id": loan}
	step := func(d deed) {
		f.t.Helper()
		d.entity, d.record = "EmployeeLoan", loan
		f.judge(d)
	}
	step(deed{
		what: "a loan that is approved", rule: "record.employeeloan.status", when: becomes("approved"),
		do:   func() answer { return approver.do(f.first, "approveEmployeeLoan", about) },
		told: []string{"EmployeeLoan status_changed to approved"},
	})
	// Its installments follow from the loan, and no rule on pay items stops them.
	f.whatever(map[string]map[string]string{"record.payrollpayitem.create": {"amount": `> 0`}, "record.payrollpayitem.status": becomes("cancelled")}, func() {
		step(deed{
			what: "a loan that is paid out", rule: "record.employeeloan.status", when: becomes("active"),
			do:   f.calls("payOutEmployeeLoan", map[string]any{"id": loan, "payment_date": "2026-06-01", "payment_method": "cash"}),
			told: []string{"EmployeeLoan status_changed to active"}, holds: map[string]any{"outstanding": 600},
		})
		item := f.one(`payroll_pay_items WHERE source_id = $1 AND source_line = 1`, loan)
		f.platform().heard("an installment", item, "PayrollPayItem created")
		step(deed{
			what: "a loan paid back slower", do: func() answer {
				return approver.do(f.first, "rescheduleEmployeeLoan", map[string]any{"id": loan, "installment_amount": 100, "next_deduction_date": due.Format(time.DateOnly)})
			},
			told: []string{"EmployeeLoan updated"}, holds: map[string]any{"installment_amount": 100},
		})
		f.platform().heard("an installment that is planned anew", item, "PayrollPayItem created", "PayrollPayItem status_changed to cancelled")
	})
	step(deed{
		what: "money that is paid back", do: f.calls("recordEmployeeLoanRepayment", map[string]any{
			"id": loan, "repayment_id": uuid.NewString(), "amount": 100, "payment_method": "cash", "payment_date": "2026-06-20",
		}),
		told: []string{"EmployeeLoan updated"}, holds: map[string]any{"outstanding": 500},
	})
	f.platform().heard("the entry of the repayment", f.one(`employee_loan_entries WHERE loan_id = $1 AND amount = -100`, loan), "EmployeeLoanEntry created")
	step(deed{
		what: "a loan that is forgiven", rule: "record.employeeloan.status", when: map[string]string{"old_status": `"active"`},
		do: func() answer {
			return approver.do(f.first, "writeOffEmployeeLoan", map[string]any{"id": loan, "reason": "A hard year"})
		},
		told: []string{"EmployeeLoan status_changed to written_off"}, holds: map[string]any{"outstanding": 0},
	})

	// A payslip that was let through takes the last of a loan, and one that is
	// undone gives it back: no rule on loans stops either.
	small := f.must("an advance", f.create(f.first, "EmployeeLoan", map[string]any{
		"employee_id": employee, "kind": "advance", "principal": 100, "installment_amount": 100, "first_deduction_date": "2026-04-30",
	}), http.StatusCreated).data["id"]
	f.must("approve it", approver.do(f.first, "approveEmployeeLoan", map[string]any{"id": small}), http.StatusOK)
	f.must("pay it out", f.do(f.first, "payOutEmployeeLoan", map[string]any{"id": small, "payment_date": "2026-04-01", "payment_method": "cash"}), http.StatusOK)
	f.whatever(map[string]map[string]string{"record.employeeloan.status": {"new_status": `"settled", "active"`}}, func() {
		run := f.approved(in2026(time.April), approver)
		f.must("undo it", approver.do(f.first, "reversePayrollRun", map[string]any{"payroll_run_id": run, "reason": "Too early"}), http.StatusOK)
	})
	f.platform().heard("an advance that payroll takes back", small, "EmployeeLoan created", "EmployeeLoan status_changed to approved",
		"EmployeeLoan status_changed to active", "EmployeeLoan status_changed to settled", "EmployeeLoan status_changed to active")
}

func (f staffFlow) payItems() {
	ana, ben := "ana-"+uuid.NewString()[:8]+"@test.local", "ben-"+uuid.NewString()[:8]+"@test.local"
	f.employee(map[string]any{"email": ana})
	f.employee(map[string]any{"email": ben})
	row := func(employee string, amount int) map[string]any {
		return map[string]any{"employee": employee, "name": "Bonus", "amount": amount, "effective_date": "2026-05-31"}
	}
	file := map[string]any{"import_id": uuid.NewString(), "rows": []any{row(ana, 100), row(ben, 900), row(ana, 950)}}
	f.whatever(map[string]map[string]string{"record.payrollpayitem.create": {"amount": `> 500`}}, func() {
		before := f.state()
		got := f.must("a file with rows the rule refuses", f.do(f.first, "importPayrollPayItems", file), http.StatusOK)
		errors, _ := got.data["errors"].([]any)
		if fmt.Sprint(got.data["created"]) != "0" || len(errors) != 2 || !strings.Contains(fmt.Sprint(errors), ownerSaysNo) || !strings.Contains(fmt.Sprint(errors), "row:2") {
			f.t.Fatalf("the import answers %v", got.data)
		}
		if !maps.Equal(before, f.state()) {
			f.t.Fatal("rows of a file the rule refuses stayed")
		}
	})
	f.must("the file without the rule", f.do(f.first, "importPayrollPayItems", file), http.StatusOK)
	if item := f.platform().heard("an item of the file", f.one(`payroll_pay_items WHERE company_id = $1 AND amount = 900`, f.companyID), "PayrollPayItem created"); item["status"] != "draft" || !alike(900, item["amount"]) {
		f.t.Fatalf("the workflows read %v", item)
	}

	worker := f.employee(map[string]any{"salary_type": "hourly", "hourly_rate": 10, "salary": 0})
	sheet := f.sheet(worker, map[string]float64{"2026-06-15": 8})
	reviewer := f.as("company_admin")
	f.must("send the hours", f.send(sheet), http.StatusOK)
	f.must("approve the hours", reviewer.do(f.first, "approveTimesheet", map[string]any{"id": sheet}), http.StatusOK)
	f.approved(in2026(time.June), reviewer)
	f.judge(deed{
		what: "paid hours that are put right", rule: "record.payrollpayitem.create", when: map[string]string{"employee_id": cell(worker)},
		do:     f.calls("correctPaidHours", map[string]any{"timesheet_id": sheet, "work_date": "2026-06-15", "hours": 6, "reason": "She left early"}),
		entity: "PayrollPayItem", made: under("pay_item_id"), told: []string{"PayrollPayItem created"}, holds: map[string]any{"amount": 20, "kind": "deduction", "status": "draft"},
	})
}

func (f staffFlow) settlement() {
	leaver := f.employee(nil)
	f.exec(`UPDATE employees SET termination_date = '2026-06-30', leaving_status = 'resigned' WHERE id = $1`, leaver)
	owed := func(amount int) map[string]any {
		return map[string]any{"employee_id": leaver, "lines": []any{map[string]any{"line_type": "other_pay", "name": "Notice pay", "amount": amount}}}
	}
	id := f.judge(deed{
		what: "a final settlement", rule: "record.finalsettlement.create", when: map[string]string{"total_pay": `> 100`},
		do:     f.calls("prepareFinalSettlement", owed(200)),
		entity: "FinalSettlement", made: under("id"), told: []string{"FinalSettlement created"}, holds: map[string]any{"status": "draft", "total_pay": 200},
	})
	f.judge(deed{
		what: "a settlement worked out again", do: f.calls("prepareFinalSettlement", owed(300)),
		entity: "FinalSettlement", record: id, told: []string{"FinalSettlement updated"}, holds: map[string]any{"total_pay": 300},
	})
	// It also pays the leave that was not taken, and takes it off the balance.
	leave := f.leaveType("Leave "+uuid.NewString()[:8], 21)
	f.must("pay out what is left of it", f.edit(f.first, "LeaveType", leave, map[string]any{"leaving_payout": "balance"}), http.StatusOK)
	f.must("say what a day pays", f.do(f.first, "updateHRSettings", map[string]any{"leaving_month_days": 30}), http.StatusOK)
	f.must("work it out with the leave", f.do(f.first, "prepareFinalSettlement", owed(300)), http.StatusOK)
	approver := f.as("company_admin")
	f.whatever(map[string]map[string]string{"record.payrollpayitem.create": {"amount": `> 0`}, "record.leavebalanceadjustment.create": {"days": `< 0`}}, func() {
		f.judge(deed{
			what: "a settlement that is approved", rule: "record.finalsettlement.status", when: becomes("approved"),
			do:     func() answer { return approver.do(f.first, "approveFinalSettlement", map[string]any{"id": id}) },
			entity: "FinalSettlement", record: id, told: []string{"FinalSettlement status_changed to approved"},
		})
	})
	item := f.one(`payroll_pay_items WHERE source_id = $1 AND name = 'Notice pay'`, id)
	f.platform().heard("its pay item", item, "PayrollPayItem created")
	f.platform().heard("the leave it pays", f.one(`leave_balance_adjustments WHERE employee_id = $1`, leaver), "LeaveBalanceAdjustment created")
	f.whatever(map[string]map[string]string{"record.payrollpayitem.status": becomes("cancelled"), "record.leavebalanceadjustment.create": {"days": `> 0`}}, func() {
		f.judge(deed{
			what: "a settlement that is cancelled", rule: "record.finalsettlement.status", when: becomes("cancelled"),
			do: func() answer {
				return approver.do(f.first, "cancelFinalSettlement", map[string]any{"id": id, "reason": "She stays"})
			},
			entity: "FinalSettlement", record: id, told: []string{"FinalSettlement status_changed to cancelled"},
		})
	})
	f.platform().heard("the pay item it takes back", item, "PayrollPayItem created", "PayrollPayItem status_changed to cancelled")
	f.platform().heard("the leave it gives back", f.one(`leave_balance_adjustments WHERE employee_id = $1 AND days > 0`, leaver), "LeaveBalanceAdjustment created")
}

func (f staffFlow) leaveAndHours() {
	annual, employee := f.leaveType("Leave "+uuid.NewString()[:8], 21), f.employee(nil)
	sunday := time.Date(time.Now().Year()+2, 3, 1, 0, 0, 0, 0, time.UTC)
	for sunday.Weekday() != time.Sunday {
		sunday = sunday.AddDate(0, 0, 1)
	}
	leave := f.judge(deed{
		what: "leave somebody asks for", rule: "record.leaverequest.create", when: map[string]string{"reason": `"A trip"`},
		do: f.calls("createLeaveRequest", map[string]any{
			"employee_id": employee, "leave_type_id": annual, "start_date": sunday, "end_date": sunday.AddDate(0, 0, 1), "reason": "A trip",
		}),
		entity: "LeaveRequest", made: under("id"), told: []string{"leave.requested"}, holds: map[string]any{"status": "pending"},
	})
	admin := peopleFlow{f.as("company_admin")}
	f.judge(deed{
		what: "leave its approvers allow", rule: "record.leaverequest.status", when: becomes("approved"),
		do:     func() answer { return admin.decide(leave, "approved") },
		entity: "LeaveRequest", record: leave, told: []string{"leave.approved to approved"},
	})
	balance := f.one(`leave_balances WHERE employee_id = $1`, employee)
	if left := f.platform().heard("the days that are left", balance, "LeaveBalance created"); !alike(19, left["balance"]) {
		f.t.Fatalf("the workflows read %v days", left["balance"])
	}
	f.judge(deed{
		what: "days HR gives", rule: "record.leavebalanceadjustment.create", when: map[string]string{"days": `> 2`},
		do:     f.calls("adjustLeaveBalance", map[string]any{"employee_id": employee, "leave_type_id": annual, "year": sunday.Year(), "days": 3, "reason": "Worked a holiday"}),
		entity: "LeaveBalanceAdjustment", made: under("adjustment_id"), told: []string{"LeaveBalanceAdjustment created"}, holds: map[string]any{"days": 3, "balance_after": 22},
	})
	f.platform().heard("the days with those of HR", balance, "LeaveBalance created", "LeaveBalance updated")

	// A reviewer approves hours, and so does whoever a rule of the company asks.
	reviewed := f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 9})
	f.must("send the hours", f.send(reviewed), http.StatusOK)
	f.put("approval.route", rule{reads: []string{"entity_type"}, answers: []string{"auto_approve", "primary_approver_role"}, rows: [][]string{{`"timesheet"`, `false`, `"company_admin"`}}})
	asked := f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 9})
	f.must("send the hours a rule asks about", f.send(asked), http.StatusOK)
	f.turnOff("approval.route")
	for sheet, approve := range map[any]func() answer{
		reviewed: func() answer { return admin.do(f.first, "approveTimesheet", map[string]any{"id": reviewed}) },
		asked:    func() answer { return admin.decide(asked, "approved") },
	} {
		f.judge(deed{
			what: "hours that are approved", rule: "record.timesheet.status", when: becomes("approved"), do: approve,
			entity: "Timesheet", record: sheet, told: []string{"Timesheet status_changed to approved"},
		})
	}

	// The hours somebody worked open their timesheet, whatever a rule says of
	// timesheets that people make.
	worker := f.employee(map[string]any{"salary_type": "hourly", "hourly_rate": 10, "salary": 0})
	f.whatever(map[string]map[string]string{"record.timesheet.create": {"employee_id": cell(worker)}}, func() {
		f.must("hours at work", f.create(f.first, "Attendance", map[string]any{
			"employee_id": worker, "work_date": "2026-06-15", "clock_in": "2026-06-15T08:00:00Z", "clock_out": "2026-06-15T14:00:00Z", "status": "present",
		}), http.StatusCreated)
	})
	f.platform().heard("the timesheet of these hours", f.one(`timesheets WHERE employee_id = $1`, worker), "Timesheet created")
}

// planned is a draft roster with one shift of the employee, in March 2031.
func (f staffFlow) planned(employee any) (schedule, shift any) {
	f.t.Helper()
	schedule = f.must("a schedule", f.create(f.first, "Schedule", map[string]any{
		"name": "Week " + uuid.NewString()[:8], "start_date": "2031-03-03", "end_date": "2031-03-09", "timezone": "UTC",
	}), http.StatusCreated).data["id"]
	start := time.Date(2031, 3, 4, 8, 0, 0, 0, time.UTC)
	shift = f.must("a shift", f.create(f.first, "Shift", map[string]any{
		"schedule_id": schedule, "employee_id": employee, "shift_start": start, "shift_end": start.Add(8 * time.Hour),
	}), http.StatusCreated).data["id"]
	return schedule, shift
}

func (f staffFlow) roster() {
	employee := f.employee(nil)
	schedule, shift := f.planned(employee)
	f.judge(deed{
		what: "a roster that is published", rule: "record.schedule.status", when: becomes("published"),
		do:     f.calls("publishSchedule", map[string]any{"id": schedule}),
		entity: "Schedule", record: schedule, told: []string{"Schedule status_changed to published"},
	})
	f.judge(deed{
		what: "a shift that is taken off", rule: "record.shift.status", when: map[string]string{"new_status": `"cancelled"`, "employee_id": cell(employee)},
		do:     f.calls("cancelShift", map[string]any{"id": shift}),
		entity: "Shift", record: shift, told: []string{"Shift status_changed to cancelled"},
	})
}

// covered is the benefit enrolment of an employee.
func (f staffFlow) covered(employee any) any {
	f.t.Helper()
	plan := f.must("a plan", f.create(f.first, "BenefitPlan", map[string]any{
		"plan_code": "P-" + uuid.NewString()[:8], "name": "Dental", "plan_type": "dental", "status": "active",
	}), http.StatusCreated).data["id"]
	return f.must("a cover", f.create(f.first, "BenefitEnrollment", map[string]any{"employee_id": employee, "benefit_plan_id": plan, "enrollment_date": "2026-01-01"}), http.StatusCreated).data["id"]
}

func (f staffFlow) talent() {
	employee, reviewer := f.employee(nil), f.employee(nil)
	review := f.must("a review", f.create(f.first, "PerformanceReview", map[string]any{
		"name": "First half", "employee_id": employee, "reviewer_id": reviewer, "review_period_start": "2026-01-01", "review_period_end": "2026-06-30", "overall_score": 2,
	}), http.StatusCreated).data["id"]
	course := f.must("a course", f.create(f.first, "TrainingCourse", map[string]any{
		"course_code": "C-" + uuid.NewString()[:8], "name": "Lifting", "course_type": "safety", "status": "active",
	}), http.StatusCreated).data["id"]
	enrolment := f.must("an enrolment", f.create(f.first, "TrainingEnrollment", map[string]any{"employee_id": employee, "course_id": course, "enrolled_at": "2026-01-10"}), http.StatusCreated).data["id"]
	cover := f.covered(employee)

	for _, d := range []deed{
		{
			what: "a review that is handed in", rule: "record.performancereview.status", when: map[string]string{"new_status": `"submitted"`, "overall_score": `< 3`},
			do: f.calls("submitPerformanceReview", map[string]any{"id": review}), entity: "PerformanceReview", record: review,
			told: []string{"PerformanceReview status_changed to submitted"},
		},
		{
			what: "a course that is passed", rule: "record.trainingenrollment.status", when: map[string]string{"new_status": `"completed"`, "score": `< 60`},
			do: f.calls("completeTrainingEnrollment", map[string]any{"id": enrolment, "completed_at": "2026-02-01", "score": "50"}), entity: "TrainingEnrollment", record: enrolment,
			told: []string{"TrainingEnrollment status_changed to completed"}, holds: map[string]any{"score": 50},
		},
		{
			what: "cover that ends", rule: "record.benefitenrollment.status", when: becomes("terminated"),
			do: f.calls("terminateBenefitEnrollment", map[string]any{"id": cover, "end_date": "2026-06-30", "reason": "Moved away"}), entity: "BenefitEnrollment", record: cover,
			told: []string{"BenefitEnrollment status_changed to terminated"}, holds: map[string]any{"termination_reason": "Moved away"},
		},
	} {
		f.judge(d)
	}
}

// applies is an application that was offered a job.
func (f staffFlow) applies(name string) any {
	f.t.Helper()
	posting := f.must("a posting", f.create(f.first, "JobPosting", map[string]any{"name": "Seller", "status": "active", "employment_type": "full_time"}), http.StatusCreated).data["id"]
	id := f.must("an application", f.create(f.first, "JobApplication", map[string]any{
		"job_posting_id": posting, "candidate_name": name, "candidate_email": "c-" + uuid.NewString()[:8] + "@test.local",
	}), http.StatusCreated).data["id"]
	for _, stage := range []string{"screening", "interview", "offer"} {
		f.must("move it to "+stage, f.edit(f.first, "JobApplication", id, map[string]any{"status": stage}), http.StatusOK)
	}
	return id
}

func (f staffFlow) applicant() {
	id := f.applies("Dora Hill")
	hire := deed{
		what: "an applicant who is hired", rule: "record.jobapplication.status", when: becomes("hired"),
		do:     f.calls("hireApplicant", map[string]any{"id": id, "hire_date": "2026-07-01"}),
		entity: "JobApplication", record: id, told: []string{"JobApplication status_changed to hired"},
	}
	f.whatever(map[string]map[string]string{"record.employee.create": {"full_name": `"Dora Hill"`}}, func() {
		f.refused("an employee the rule refuses", hire.do(), "record.employee.create", ownerSaysNo)
		f.is("the application of somebody the rule refuses", "JobApplication", id, "offer")
	})
	f.judge(hire)
	f.platform().heard("the new employee", f.one(`employees WHERE full_name = 'Dora Hill' AND company_id = $1`, f.companyID), "employee.hired")
}

func (f staffFlow) commission() {
	entryOf := func(invoice any) string {
		f.t.Helper()
		return f.one(`commission_entries WHERE invoice_id = $1`, invoice)
	}
	seller, trainee := f.employee(nil), f.employee(nil)
	f.whatever(map[string]map[string]string{"record.commissionentry.create": {"employee_id": cell(trainee)}}, func() {
		invoice := f.invoiced(trainee)
		f.quiet()
		if n := f.count(`commission_entries WHERE employee_id = $1`, trainee); n != 0 {
			f.t.Fatalf("%d entries the rule refuses for %v", n, invoice)
		}
		f.platform().heard("the commission of somebody else", entryOf(f.sold(seller)), "CommissionEntry created")
	})
	entry := entryOf(f.sold(seller))
	if told := f.platform().heard("a new commission", entry, "CommissionEntry created"); !alike(20, told["commission_amount"]) || told["employee_id"] != seller || told["status"] != "pending" {
		f.t.Fatalf("the workflows read %v", told)
	}
	about := map[string]any{"id": entry}
	f.judge(deed{
		what: "a commission that is approved", rule: "record.commissionentry.status", when: map[string]string{"new_status": `"approved"`, "commission_amount": `> 10`},
		do:     f.calls("approveCommissionEntries", about),
		entity: "CommissionEntry", record: entry, told: []string{"CommissionEntry status_changed to approved"}, holds: map[string]any{"approved_by": f.userID},
	})
	f.judge(deed{
		what: "a commission that is paid", rule: "record.commissionentry.status", when: becomes("paid"),
		do:     f.calls("markCommissionEntriesPaid", map[string]any{"id": entry, "payment_method": "bank"}),
		entity: "CommissionEntry", record: entry, told: []string{"CommissionEntry status_changed to paid"}, holds: map[string]any{"payment_method": "bank"},
	})
	f.judge(deed{
		what: "a commission that is voided", rule: "record.commissionentry.status", when: becomes("voided"),
		do:     f.calls("voidCommissionEntries", map[string]any{"id": entryOf(f.sold(seller)), "reason": "Sold to himself"}),
		entity: "CommissionEntry", made: func(answer) any {
			return f.one(`commission_entries WHERE employee_id = $1 AND status = 'voided'`, seller)
		},
		told: []string{"CommissionEntry created", "CommissionEntry status_changed to voided"}, holds: map[string]any{"void_reason": "Sold to himself"},
	})

	// Paid with payroll, a commission is paid with its payslip, and owed again
	// when that payment comes back.
	f.must("pay commission with payroll", f.do(f.first, "updateHRSettings", map[string]any{"commission_with_payroll": true}), http.StatusOK)
	entry = entryOf(f.sold(seller))
	f.must("approve it", f.do(f.first, "approveCommissionEntries", map[string]any{"id": entry}), http.StatusOK)
	today := time.Now().UTC()
	run := f.approved(month(today.AddDate(0, 0, 1-today.Day())), f.as("company_admin"))
	slip := f.slip(run, seller)
	f.judge(deed{
		what: "a commission that payroll pays", rule: "record.commissionentry.status", when: becomes("paid"),
		do:     f.calls("payPayrollRun", map[string]any{"payroll_run_id": run, "payment_id": uuid.NewString(), "payslip_ids": []string{slip}, "payment_date": today.Format(time.DateOnly)}),
		entity: "CommissionEntry", record: entry, told: []string{"CommissionEntry status_changed to paid"}, holds: map[string]any{"payment_method": "payroll"},
	})
	f.whatever(map[string]map[string]string{"record.commissionentry.status": becomes("approved")}, func() {
		f.must("the bank sends it back", f.do(f.first, "markPayslipPaymentFailed", map[string]any{
			"payslip_id": slip, "return_id": uuid.NewString(), "reason": "Account closed", "return_date": today.Format(time.DateOnly),
		}), http.StatusOK)
	})
	f.platform().heard("a commission whose payment came back", entry, "CommissionEntry created", "CommissionEntry status_changed to approved", "CommissionEntry updated",
		"CommissionEntry status_changed to paid", "CommissionEntry status_changed to approved")
	f.must("pay commission on its own", f.do(f.first, "updateHRSettings", map[string]any{"commission_with_payroll": false}), http.StatusOK)

	// Commission that a seller gives back in cash goes into the drawer.
	manager, till, back := f.as("company_admin"), uuid.NewString(), uuid.NewString()
	f.exec(`UPDATE employees SET user_id = $1 WHERE id = $2`, manager.userID, f.employee(nil))
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'closed')`, till, f.tenantID, f.companyID)
	f.exec(`INSERT INTO commission_entries (id, tenant_id, company_id, employee_id, entry_type, commission_amount, status) VALUES ($1, $2, $3, $4, 'return_clawback', -5, 'approved')`,
		back, f.tenantID, f.companyID, seller)
	opened := f.must("open the till", manager.do(f.first, "openPosSession", map[string]any{"register_id": till, "opening_balance": 100}), http.StatusOK)
	session, _ := opened.data["session"].(map[string]any)
	f.judge(deed{
		what: "commission that is given back in cash", rule: "record.commissionentry.status", when: becomes("paid"),
		do: func() answer {
			return manager.do(f.first, "markCommissionEntriesPaid", map[string]any{"id": back, "payment_method": "cash", "register_id": till, "session_id": session["id"]})
		},
		entity: "CommissionEntry", record: back, told: []string{"CommissionEntry status_changed to paid"}, holds: map[string]any{"payment_method": "cash"},
	})
	if n := f.count(`cash_movements WHERE session_id = $1 AND reference_id = $2 AND movement_type = 'pay_in' AND amount = 5`, session["id"], back); n != 1 {
		f.t.Fatalf("%d movements put the cash into the drawer, want 1", n)
	}

	// What was never sold earns nothing, whatever a rule says.
	invoice := f.sold(seller)
	f.whatever(map[string]map[string]string{"record.commissionentry.create": {"commission_amount": `< 1000`}, "record.commissionentry.status": becomes("voided")}, func() {
		f.must("cancel the invoice", f.edit(f.first, "Invoice", invoice, map[string]any{"status": "cancelled", "void_reason": "A mistake"}), http.StatusOK)
		f.soon("its commission is taken back", func() bool { return f.earned(invoice) == 0 })
	})
	f.platform().heard("the commission of a cancelled invoice", entryOf(invoice), "CommissionEntry created", "CommissionEntry status_changed to voided")
}

func (f staffFlow) tips() {
	employee := f.tipped(15, 100)
	f.judge(deed{
		what: "tips that are paid out", rule: "record.tipentry.status", when: map[string]string{"new_status": `"paid"`, "amount": `> 10`},
		do:     f.calls("payoutTips", map[string]any{"employee_id": employee, "up_to": "2026-06-30", "method": "bank", "idempotency_key": uuid.NewString()}),
		entity: "TipEntry", record: f.one(`tip_entries WHERE employee_id = $1`, employee),
		told: []string{"TipEntry status_changed to paid"}, holds: map[string]any{"amount": 15, "payout_method": "bank"},
	})
}

// lastDay: the night ends the employment of whoever has worked their last day.
// Somebody a rule keeps does not hold the others up, and nobody stays on a
// roster after they left.
func (f staffFlow) lastDay() {
	kept, gone := f.employee(map[string]any{"job_title": "Baker"}), f.employee(nil)
	_, shift := f.planned(gone)
	day := time.Now().UTC().AddDate(0, 0, -3)
	for i, employee := range []any{kept, gone} {
		f.exec(`UPDATE employees SET termination_date = $1::date, leaving_status = 'resigned' WHERE id = $2`, day.AddDate(0, 0, i).Format(time.DateOnly), employee)
	}
	f.whatever(map[string]map[string]string{
		"record.employee.status": {"new_status": `"resigned"`, "job_title": `"Baker"`}, "record.shift.status": becomes("cancelled"),
	}, func() {
		f.platform().runJobs("hr")
		f.soon("the night ends the employment", func() bool { return f.read("Employee", gone)["employment_status"] == "resigned" })
		f.soon("the leaver is off the roster", func() bool { return f.read("Shift", shift)["status"] == "cancelled" })
	})
	if status := f.read("Employee", kept)["employment_status"]; status != "active" {
		f.t.Fatalf("the night made somebody a rule keeps %v", status)
	}
	f.platform().heard("somebody who left", gone, "employee.hired", "employee.terminated to resigned")
	f.platform().heard("the shift of somebody who left", shift, "Shift created", "Shift status_changed to cancelled")
}

// raises: the workflows hear of a new pay when it is planned, counts, is called
// off or is held up. What leaves the company names no pay.
func (f staffFlow) raises() {
	const planned, applied, cancelled = "EmployeeChange created", "EmployeeChange status_changed to applied", "EmployeeChange status_changed to cancelled"
	today := time.Now().UTC()
	raise := func(employee any, from time.Time, salary int) any {
		f.t.Helper()
		return f.must("a raise", f.do(f.first, "changeEmployeePay", map[string]any{
			"employee_id": employee, "effective_from": from.Format(time.DateOnly), "salary": salary, "reason": "A raise",
		}), http.StatusOK).data["id"]
	}
	ana := f.employee(nil)
	change := raise(ana, today.AddDate(1, 0, 0), 1100)
	told := f.platform().heard("a raise next year", change, planned)
	if pay, _ := told["changes"].(map[string]any); told["employee_id"] != ana || told["status"] != "scheduled" || !alike(1100, pay["salary"]) {
		f.t.Fatalf("the workflows read %v", told)
	}
	if left, _ := entitypolicy.OutboundEventPayload("entity.created", told)["changes"].(map[string]any); len(left) != 0 {
		f.t.Fatalf("the new pay leaves the company: %v", left)
	}
	f.must("call it off", f.do(f.first, "cancelEmployeeChange", map[string]any{"id": change}), http.StatusOK)
	f.platform().heard("a raise that is called off", change, planned, cancelled)
	f.platform().heard("a raise since yesterday", raise(ana, today.AddDate(0, 0, -1), 1200), planned, applied)
	f.must("put the pay right", f.edit(f.first, "Employee", ana, map[string]any{"salary": 1250}), http.StatusOK)
	f.platform().heard("pay that is put right", f.one(`employee_changes WHERE employee_id = $1 AND source = 'edit'`, ana), planned)
	change = raise(ana, today.AddDate(1, 0, 0), 1300)
	f.must("she leaves", f.edit(f.first, "Employee", ana, map[string]any{"employment_status": "resigned", "termination_date": today.Format(time.DateOnly)}), http.StatusOK)
	f.platform().heard("a raise of somebody who leaves", change, planned, cancelled)

	held, due := raise(f.employee(map[string]any{"job_title": "Baker"}), today.AddDate(1, 0, 0), 1100), raise(f.employee(nil), today.AddDate(1, 0, 0), 1100)
	f.exec(`UPDATE employee_changes SET effective_from = $1::date WHERE id = ANY($2)`, today.AddDate(0, 0, -1).Format(time.DateOnly), []string{fmt.Sprint(held), fmt.Sprint(due)})
	f.whatever(map[string]map[string]string{"record.employee.update": {"job_title": `"Baker"`}}, func() {
		f.platform().runJobs("hr")
		f.soon("the raise counts", func() bool { return f.count(`employee_changes WHERE id = $1 AND status = 'applied'`, due) == 1 })
	})
	f.platform().heard("a raise that counts tonight", due, planned, applied)
	if told := f.platform().heard("a raise a rule holds up", held, planned, "EmployeeChange updated"); !strings.Contains(fmt.Sprint(told["problem"]), ownerSaysNo) {
		f.t.Fatalf("the workflows read %v", told)
	}
	f.offers("EmployeeChange")
}

// onEvent publishes a workflow that takes a step on each record of a type that
// an event is about, and returns how it ends.
func (f staffFlow) onEvent(event, entity, action string) (stop func()) {
	f.t.Helper()
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := f.automation("/workflows")
	id := fmt.Sprint(f.must("save a workflow", f.ask(http.MethodPost, f.first, path, map[string]any{
		"name": action + " it", "trigger": "erp_event", "enabled": true,
		"nodes": []map[string]any{
			{"id": "trigger", "name": "It happens", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{input("eventName", event), input("entityType", entity)}},
			{"id": "act", "name": "Act on it", "type": "erp-record-action", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", entity), input("entityId", "{{entity.id}}"), input("action", action), input("reason", "Tell us more"),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "act"}},
	}), http.StatusCreated).data["id"])
	f.must("publish it", f.ask(http.MethodPost, f.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
	return func() {
		f.must("delete it", f.ask(http.MethodDelete, f.first, path+"/"+id, nil), http.StatusOK, http.StatusNoContent)
	}
}

func (f staffFlow) steps() {
	stop := f.onEvent("entity.created", "CommissionEntry", "approve")
	entry := f.one(`commission_entries WHERE invoice_id = $1`, f.sold(f.employee(nil)))
	f.soon("the workflow approves the commission", func() bool { return f.read("CommissionEntry", entry)["status"] == "approved" })
	stop()

	review := f.must("a review", f.create(f.first, "PerformanceReview", map[string]any{
		"name": "Second half", "employee_id": f.employee(nil), "reviewer_id": f.employee(nil), "review_period_start": "2026-07-01", "review_period_end": "2026-12-31", "overall_score": 3,
	}), http.StatusCreated).data["id"]
	stop = f.onEvent("entity.status_changed", "PerformanceReview", "reject")
	f.must("hand it in", f.do(f.first, "submitPerformanceReview", map[string]any{"id": review}), http.StatusOK)
	f.soon("the workflow sends the review back", func() bool {
		row := f.read("PerformanceReview", review)
		return row["status"] == "draft" && row["rejection_reason"] == "Tell us more"
	})
	stop()
}

// actions: a rule on what people do reads the record they do it to, and what
// they ask for.
func (f staffFlow) actions() {
	for function, asked := range map[string][]string{
		"completeTrainingEnrollment": {"completed_at", "id", "score"},
		"terminateBenefitEnrollment": {"end_date", "id", "reason"},
		"submitPerformanceReview":    {"id"},
	} {
		var guide rulehooks.Guide
		raw, _ := json.Marshal(f.must("read the guide", f.ask(http.MethodGet, f.first, f.automation("/logic/action."+function+"/guide"), nil), http.StatusOK).data)
		if err := json.Unmarshal(raw, &guide); err != nil {
			f.t.Fatal(err)
		}
		var offered []string
		for _, group := range guide.Reads {
			for _, field := range group.Fields {
				if group.Name == rulehooks.FactRequest {
					offered = append(offered, field.Name)
				}
			}
		}
		if slices.Sort(offered); !slices.Equal(offered, asked) || guide.Loose {
			f.t.Errorf("a rule on %s can read %q of the request, want %q", function, offered, asked)
		}
	}

	schedule, _ := f.planned(f.employee(nil))
	entry := f.one(`commission_entries WHERE invoice_id = $1`, f.sold(f.employee(nil)))
	person := f.employee(map[string]any{"job_title": "Baker"})
	f.must("a raise next year", f.do(f.first, "changeEmployeePay", map[string]any{
		"employee_id": person, "effective_from": fmt.Sprint(time.Now().Year()+1) + "-03-01", "salary": 1100, "reason": "A raise",
	}), http.StatusOK)
	planned := f.one(`employee_changes WHERE employee_id = $1 AND status = 'scheduled'`, person)
	for function, about := range map[string]struct {
		field, cell string
		payload     map[string]any
	}{
		"publishSchedule":          {"start_date", `"2031-03-03"`, map[string]any{"id": schedule}},
		"approveCommissionEntries": {"commission_amount", `> 10`, map[string]any{"id": entry}},
		"hireApplicant":            {"candidate_name", `"Emil Hill"`, map[string]any{"id": f.applies("Emil Hill")}},
		"cancelEmployeeChange":     {"job_title", `"Baker"`, map[string]any{"id": planned, "employee_id": person}},
		"terminateBenefitEnrollment": {"request.reason", `"Moved away"`, map[string]any{
			"id": f.covered(person), "end_date": "2026-06-30", "reason": "Moved away",
		}},
	} {
		key := "action." + function
		before := f.state()
		f.platform().refuseWhen(key, ownerSaysNo, map[string]string{about.field: about.cell})
		f.refused(function+", which the rule refuses", f.do(f.first, function, about.payload), key, ownerSaysNo)
		if !maps.Equal(before, f.state()) {
			f.t.Fatalf("%s: something stayed", function)
		}
		f.turnOff(key)
		if function == "cancelEmployeeChange" {
			f.must("the change of somebody else", f.do(f.first, function, map[string]any{"id": planned, "employee_id": f.employee(nil)}), http.StatusNotFound)
		}
		f.must(function+" without the rule", f.do(f.first, function, about.payload), http.StatusOK)
	}
}

// named: whoever is refused by a rule the company wrote is led to that rule.
func (f staffFlow) named() {
	schedule, _ := f.planned(f.employee(nil))
	refusals := map[string]struct {
		rule   rule
		do     func() answer
		reason string
	}{
		"scheduling.roster_policy": {
			rule{reads: []string{"employee_role"}, answers: []string{"max_weekly_hours"}, rows: [][]string{{``, `4`}}},
			f.calls("publishSchedule", map[string]any{"id": schedule}), "the limit is 4",
		},
		"hr.leave.policy": {
			rule{reads: []string{"requested_days"}, answers: []string{"allowed", "reason"}, rows: [][]string{{``, `false`, `"stocktaking"`}}},
			func() answer { return f.leave(f.leaveType("Named", 21), 2) }, "(stocktaking)",
		},
		"timesheets.overtime_policy": {
			rule{reads: []string{"daily_hours"}, answers: []string{"allowed", "reason"}, rows: [][]string{{``, `false`, `"closed that day"`}}},
			func() answer { return f.send(f.sheet(f.employee(nil), map[string]float64{"2026-06-15": 8})) }, "(closed that day)",
		},
		"tips.guard_policy": {
			rule{reads: []string{"operation"}, answers: []string{"allowed", "reason"}, rows: [][]string{{``, `false`, `"too_large"`}}},
			func() answer {
				return f.do(f.first, "payoutTips", map[string]any{"employee_id": f.tipped(10, 100), "up_to": "2026-06-30", "method": "bank", "idempotency_key": uuid.NewString()})
			}, "(too large)",
		},
	}
	for key, refusal := range refusals {
		f.put(key, refusal.rule)
		got := refusal.do()
		if got.details["rule"] != key || got.details["rule_title"] == "" {
			f.t.Errorf("%s refuses with %d %q %v", key, got.status, got.message, got.details)
		}
		f.says(key, got, refusal.reason)
		f.turnOff(key)
	}
}
