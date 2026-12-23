//go:build integration

package http_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// The standard chart's account for what employees owe the company.
const employeeAdvances = "1150"

// loan writes a loan for an employee, as the person who runs payroll.
func (f *payrollFlow) loan(employee string, principal, monthly float64, first string) string {
	f.t.Helper()
	return f.create(flowRunner, "EmployeeLoan", map[string]any{
		"employee_id": employee, "kind": "loan", "principal": principal, "installment_amount": monthly, "first_deduction_date": first,
	})
}

// lent writes a loan, has it approved and hands the money over.
func (f *payrollFlow) lent(employee string, principal, monthly float64, first, paidOn string) string {
	f.t.Helper()
	id := f.loan(employee, principal, monthly, first)
	f.call(flowApprover, "approveEmployeeLoan", map[string]any{"id": id})
	f.call(flowRunner, "payOutEmployeeLoan", map[string]any{"id": id, "payment_account_id": f.account("1010"), "payment_date": paidOn})
	return id
}

func (f *payrollFlow) storedLoan(id string) map[string]any {
	f.t.Helper()
	return f.row(`SELECT * FROM employee_loans WHERE id = $1`, id)
}

// plan is the instalments a loan still waits for, as "date amount", and
// checks they and those on unapproved runs are exactly what is owed.
func (f *payrollFlow) plan(id string) []string {
	f.t.Helper()
	out := []string{}
	raw := f.row(`SELECT coalesce(jsonb_agg(to_char(effective_date, 'YYYY-MM-DD') || ' ' || trim_scale(amount) ORDER BY effective_date, source_line, amount), '[]'::jsonb) AS plan
		FROM payroll_pay_items WHERE source_type = 'employee_loan' AND source_id = $1 AND status = 'approved'`, id)["plan"]
	for _, v := range raw.([]any) {
		out = append(out, v.(string))
	}
	owed := f.row(`SELECT l.outstanding = coalesce((SELECT sum(i.amount) FROM payroll_pay_items i LEFT JOIN payroll_runs r ON r.id = i.paid_in_run_id
			WHERE i.source_type = 'employee_loan' AND i.source_id = l.id AND (i.status = 'approved' OR (i.status = 'in_run' AND r.status = 'calculated'))), 0) AS planned,
		l.outstanding = coalesce((SELECT sum(amount) FROM employee_loan_entries WHERE loan_id = l.id), 0) AS recorded
		FROM employee_loans l WHERE l.id = $1`, id)
	require.Equal(f.t, map[string]any{"planned": true, "recorded": true}, owed, "what is owed, planned and recorded must agree")
	return out
}

// with is a request sent again with one field changed.
func with(req map[string]any, field string, value any) map[string]any {
	out := maps.Clone(req)
	out[field] = value
	return out
}

func june(run map[string]any) map[string]any {
	out := map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"}
	for k, v := range run {
		out[k] = v
	}
	return out
}

// A loan is asked for, approved by somebody else, paid out once, and comes
// off pay a month at a time until nothing is owed. The ledger's receivable
// follows it all the way.
func TestEmployeeLoanThroughPayrollHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000})

	bad := func(data map[string]any) {
		t.Helper()
		row := map[string]any{"employee_id": hana, "kind": "loan", "principal": 1000, "installment_amount": 300, "first_deduction_date": "2026-05-31"}
		for k, v := range data {
			row[k] = v
		}
		rec := f.serve(f.entities, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/EmployeeLoan", row)
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%v: %s", data, rec.Body.String())
	}
	bad(map[string]any{"principal": -1})
	bad(map[string]any{"principal": 10.005})
	bad(map[string]any{"installment_amount": 1001})
	bad(map[string]any{"installment_amount": 1})
	bad(map[string]any{"kind": "gift"})
	bad(map[string]any{"employee_id": f.employee("Gone", map[string]any{"termination_date": "2026-01-31"})})

	id := f.loan(hana, 1000, 300, "2026-05-31")
	require.Equal(t, "requested", f.storedLoan(id)["status"])
	require.Equal(t, http.StatusOK, f.edit("EmployeeLoan", id, map[string]any{"principal": 900}))
	require.Equal(t, http.StatusOK, f.edit("EmployeeLoan", id, map[string]any{"principal": 1000}))
	require.EqualValues(t, 0, f.storedLoan(id)["outstanding"])
	f.refused(flowRunner, "approveEmployeeLoan", map[string]any{"id": id}, http.StatusForbidden)
	pay := map[string]any{"id": id, "payment_account_id": f.account("1010"), "payment_date": "2026-05-10", "reference": "TRF-7"}
	f.refused(flowRunner, "payOutEmployeeLoan", pay, http.StatusUnprocessableEntity)
	other := uuid.NewString()
	require.Equal(t, http.StatusNotFound, f.serve(f.fns, other, other, flowApprover, http.MethodPost, "/approveEmployeeLoan", map[string]any{"id": id}).Code)
	require.Equal(t, "approved", f.call(flowApprover, "approveEmployeeLoan", map[string]any{"id": id})["status"])
	// Once decided, the terms no longer change through a plain edit.
	require.Equal(t, http.StatusConflict, f.edit("EmployeeLoan", id, map[string]any{"principal": 5000}))
	require.Equal(t, http.StatusNotFound, f.serve(f.fns, other, other, flowRunner, http.MethodPost, "/payOutEmployeeLoan", pay).Code)

	// Two people hand it over at once: the money leaves once.
	var wg sync.WaitGroup
	done := make([]bool, 2)
	for i := range done {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/payOutEmployeeLoan", pay)
			var out struct {
				Data map[string]any `json:"data"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &out)
			done[i] = rec.Code == http.StatusOK && out.Data["already_done"] != true
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []bool{true, false}, done)
	// Paid out again another way is not the payment that was made.
	for field, value := range map[string]any{"payment_account_id": f.account("1000"), "payment_date": "2026-05-11", "payment_method": "cash", "reference": "TRF-8"} {
		require.Contains(t, f.refused(flowRunner, "payOutEmployeeLoan", with(pay, field, value), http.StatusConflict), "other details", field)
	}
	require.Equal(t, true, f.call(flowRunner, "payOutEmployeeLoan", map[string]any{"id": id})["already_done"])
	key := "employee-loan:" + id
	require.Equal(t, map[string]float64{employeeAdvances: 1000, "1010": -1000}, f.journal(key))
	require.Equal(t, "2026-05-10", f.journalDate(key))
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employee_loan_entries WHERE loan_id = $1`, id))
	// 31 May, 30 June, 31 July, and the last one takes the rest.
	require.Equal(t, []string{"2026-05-31 300", "2026-06-30 300", "2026-07-31 300", "2026-08-31 100"}, f.plan(id))
	item := f.row(`SELECT id FROM payroll_pay_items WHERE source_id = $1 AND source_line = 1`, id)["id"]
	require.Contains(t, f.refused(flowApprover, "cancelPayrollPayItem", map[string]any{"id": item, "reason": "no"}, http.StatusConflict), "staff loan")

	may := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-31"})
	slip := f.slip(may["id"], hana)
	require.EqualValues(t, 700, slip["net_pay"])
	require.EqualValues(t, 300, slip["advance_recovered"])
	require.EqualValues(t, 1000, f.storedLoan(id)["outstanding"], "nothing is repaid until the run is approved")
	require.Len(t, f.plan(id), 3)
	f.approveRun(may["id"])
	require.EqualValues(t, 700, f.storedLoan(id)["outstanding"])
	require.Equal(t, map[string]float64{"6000": 1000, employeeAdvances: -300, "2110": -700}, f.journal("payroll-run:"+may["id"].(string)))
	require.Len(t, f.plan(id), 3)

	// Undone, the run gives the instalment back.
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": may["id"], "reason": "wrong hours"})
	require.EqualValues(t, 1000, f.storedLoan(id)["outstanding"])
	require.Len(t, f.plan(id), 4)
	again := f.run(map[string]any{"period_start": "2026-05-01", "period_end": "2026-05-31", "pay_date": "2026-05-31"})
	f.approveRun(again["id"])
	for _, month := range [][2]string{{"2026-06-01", "2026-06-30"}, {"2026-07-01", "2026-07-31"}, {"2026-08-01", "2026-08-31"}} {
		require.Equal(t, "active", f.storedLoan(id)["status"])
		run := f.run(map[string]any{"period_start": month[0], "period_end": month[1], "pay_date": month[1]})
		f.approveRun(run["id"])
	}
	require.EqualValues(t, 0, f.storedLoan(id)["outstanding"])
	require.Equal(t, "settled", f.storedLoan(id)["status"])
	require.Empty(t, f.plan(id))
	require.EqualValues(t, 0, f.row(`SELECT coalesce(sum(l.debit - l.credit), 0) AS owed FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE a.company_id = $1 AND a.account_code LIKE '%1150'`, f.companyID)["owed"], "the receivable is cleared")
}

// Pay that does not cover an instalment takes what it can; the rest waits.
func TestEmployeeLoanLargerThanPayHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	sami := f.employee("Sami", map[string]any{"salary": 200})
	id := f.lent(sami, 500, 500, "2026-06-15", "2026-06-01")
	run := f.run(june(nil))
	require.EqualValues(t, 0, f.slip(run["id"], sami)["net_pay"])
	require.Equal(t, []string{"2026-06-15 300"}, f.plan(id))
	f.call(flowRunner, "cancelPayrollRun", map[string]any{"payroll_run_id": run["id"]})
	require.Equal(t, []string{"2026-06-15 200", "2026-06-15 300"}, f.plan(id))
	run = f.run(june(nil))
	f.approveRun(run["id"])
	require.EqualValues(t, 300, f.storedLoan(id)["outstanding"])
	require.Equal(t, []string{"2026-06-15 300"}, f.plan(id))
}

// Money paid back outside payroll comes off the last instalments, once, and
// can be undone.
func TestEmployeeLoanRepaymentHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000})
	id := f.lent(hana, 900, 300, "2026-06-30", "2026-06-01")
	repay := func(repaymentID string, amount float64) map[string]any {
		return map[string]any{"id": id, "repayment_id": repaymentID, "amount": amount, "payment_account_id": f.account("1000"), "payment_method": "cash", "payment_date": "2026-06-20"}
	}
	f.refused(flowRunner, "recordEmployeeLoanRepayment", repay("no", 100), http.StatusUnprocessableEntity)
	f.refused(flowRunner, "recordEmployeeLoanRepayment", repay(uuid.NewString(), 901), http.StatusUnprocessableEntity)
	early := repay(uuid.NewString(), 100)
	early["payment_date"] = "2026-05-31"
	f.refused(flowRunner, "recordEmployeeLoanRepayment", early, http.StatusUnprocessableEntity)

	first := uuid.NewString()
	out := f.call(flowRunner, "recordEmployeeLoanRepayment", repay(first, 400))
	require.EqualValues(t, 500, out["outstanding"])
	require.Equal(t, map[string]float64{"1000": 400, employeeAdvances: -400}, f.journal("employee-loan-repayment:"+first))
	require.Equal(t, []string{"2026-06-30 300", "2026-07-30 200"}, f.plan(id))
	require.Equal(t, true, f.call(flowRunner, "recordEmployeeLoanRepayment", repay(first, 400))["already_done"])
	f.refused(flowRunner, "recordEmployeeLoanRepayment", repay(first, 401), http.StatusConflict)
	for field, value := range map[string]any{"payment_account_id": f.account("1010"), "payment_date": "2026-06-21", "payment_method": "bank", "reference": "CHQ-1"} {
		require.Contains(t, f.refused(flowRunner, "recordEmployeeLoanRepayment", with(repay(first, 400), field, value), http.StatusConflict), "other details", field)
	}
	require.EqualValues(t, 500, f.storedLoan(id)["outstanding"])

	// June's payslip holds 300 of it: only the other 200 can be paid back now.
	run := f.run(june(nil))
	require.Contains(t, f.refused(flowRunner, "recordEmployeeLoanRepayment", repay(uuid.NewString(), 500), http.StatusConflict), "not approved yet")
	f.refused(flowApprover, "writeOffEmployeeLoan", map[string]any{"id": id, "reason": "gift"}, http.StatusConflict)
	last := uuid.NewString()
	f.call(flowRunner, "recordEmployeeLoanRepayment", repay(last, 200))
	f.approveRun(run["id"])
	require.Equal(t, "settled", f.storedLoan(id)["status"])
	f.refused(flowRunner, "recordEmployeeLoanRepayment", repay(uuid.NewString(), 1), http.StatusConflict)

	// The cheque bounced: it is owed again, and planned again.
	undo := map[string]any{"entry_id": last, "reason": "cheque came back"}
	f.refused(flowApprover, "reverseEmployeeLoanEntry", map[string]any{"entry_id": last}, http.StatusUnprocessableEntity)
	other := uuid.NewString()
	require.Equal(t, http.StatusNotFound, f.serve(f.fns, other, other, flowApprover, http.MethodPost, "/reverseEmployeeLoanEntry", undo).Code)
	out = f.call(flowApprover, "reverseEmployeeLoanEntry", undo)
	require.Equal(t, "active", out["status"])
	require.Equal(t, map[string]float64{"1000": -200, employeeAdvances: 200}, f.journal("employee-loan-reversal:"+last))
	require.Len(t, f.plan(id), 1)
	require.Equal(t, true, f.call(flowApprover, "reverseEmployeeLoanEntry", undo)["already_done"])
	require.EqualValues(t, 200, f.storedLoan(id)["outstanding"])
	taken := f.row(`SELECT id FROM employee_loan_entries WHERE loan_id = $1 AND entry_type = 'payroll'`, id)["id"]
	require.Contains(t, f.refused(flowApprover, "reverseEmployeeLoanEntry", map[string]any{"entry_id": taken, "reason": "x"}, http.StatusUnprocessableEntity), "payroll run")
}

// What will not come back is written off as an expense, by someone who
// approves payroll, and that can be undone. A loan handed back at once is
// cancelled, with its payment.
func TestEmployeeLoanWriteOffAndCancelHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000})
	id := f.lent(hana, 900, 300, "2026-06-30", "2026-06-01")
	f.approveRun(f.run(june(nil))["id"])
	f.refused(flowApprover, "cancelEmployeeLoan", map[string]any{"id": id, "reason": "mistake"}, http.StatusConflict)
	f.refused(flowApprover, "writeOffEmployeeLoan", map[string]any{"id": id}, http.StatusUnprocessableEntity)
	out := f.call(flowApprover, "writeOffEmployeeLoan", map[string]any{"id": id, "reason": "Left the country"})
	require.Equal(t, "written_off", out["status"])
	require.Empty(t, f.plan(id))
	entry := f.row(`SELECT id, amount FROM employee_loan_entries WHERE loan_id = $1 AND entry_type = 'write_off'`, id)
	require.EqualValues(t, -600, entry["amount"])
	booked := f.journal("employee-loan-write-off:" + entry["id"].(string))
	require.EqualValues(t, -600, booked[employeeAdvances])
	require.Len(t, booked, 2)
	require.Equal(t, true, f.call(flowApprover, "writeOffEmployeeLoan", map[string]any{"id": id, "reason": "again"})["already_done"])
	f.call(flowApprover, "reverseEmployeeLoanEntry", map[string]any{"entry_id": entry["id"], "reason": "came back to work"})
	require.EqualValues(t, 600, f.storedLoan(id)["outstanding"])
	require.Len(t, f.plan(id), 2)

	other := f.lent(hana, 50, 50, "2026-07-31", "2026-07-01")
	cancel := map[string]any{"id": other, "reason": "Paid to the wrong person"}
	require.Equal(t, "cancelled", f.call(flowApprover, "cancelEmployeeLoan", cancel)["status"])
	require.Equal(t, true, f.call(flowApprover, "cancelEmployeeLoan", cancel)["already_done"])
	require.Empty(t, f.plan(other))
	paidOut := f.row(`SELECT id FROM employee_loan_entries WHERE loan_id = $1 AND entry_type = 'paid_out'`, other)["id"].(string)
	require.Equal(t, map[string]float64{"1010": 50, employeeAdvances: -50}, f.journal("employee-loan-reversal:"+paidOut))

	turnedDown := f.loan(hana, 50, 50, "2026-07-31")
	f.refused(flowApprover, "rejectEmployeeLoan", map[string]any{"id": turnedDown}, http.StatusUnprocessableEntity)
	require.Equal(t, "rejected", f.call(flowApprover, "rejectEmployeeLoan", map[string]any{"id": turnedDown, "reason": "not now"})["status"])
	f.refused(flowApprover, "approveEmployeeLoan", map[string]any{"id": turnedDown}, http.StatusConflict)
}

// The last pay of somebody who leaves takes everything they still owe.
func TestLeaverRepaysTheWholeLoanHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	leaver := f.employee("Omar", map[string]any{"salary": 1000, "termination_date": nil})
	stays := f.employee("Mona", map[string]any{"salary": 1000})
	id := f.lent(leaver, 600, 100, "2026-06-30", "2026-06-01")
	kept := f.lent(stays, 600, 100, "2026-06-30", "2026-06-01")
	f.exec(`UPDATE employees SET termination_date = '2026-06-30' WHERE id = $1`, leaver)
	run := f.run(june(nil))
	require.EqualValues(t, 600, f.slip(run["id"], leaver)["advance_recovered"])
	require.EqualValues(t, 100, f.slip(run["id"], stays)["advance_recovered"])
	f.approveRun(run["id"])
	require.Equal(t, "settled", f.storedLoan(id)["status"])
	require.Len(t, f.plan(kept), 5)
}

// Instalments payroll has not taken yet can be changed.
func TestRescheduleEmployeeLoanHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000})
	today := time.Now().UTC()
	day := func(months int) string {
		return time.Date(today.Year(), today.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	id := f.lent(hana, 900, 300, day(1), day(0))
	require.Equal(t, []string{day(1) + " 300", day(2) + " 300", day(3) + " 300"}, f.plan(id))
	move := map[string]any{"id": id, "installment_amount": 450, "next_deduction_date": day(3)}
	f.call(flowApprover, "rescheduleEmployeeLoan", move)
	require.Equal(t, []string{day(3) + " 450", day(4) + " 450"}, f.plan(id))
	require.EqualValues(t, 450, f.storedLoan(id)["installment_amount"])
	move["installment_amount"] = 0
	f.refused(flowApprover, "rescheduleEmployeeLoan", move, http.StatusUnprocessableEntity)
	move["installment_amount"], move["next_deduction_date"] = 450, "2020-01-01"
	f.refused(flowApprover, "rescheduleEmployeeLoan", move, http.StatusUnprocessableEntity)
}

// Staff ask for an advance themselves only where the company lets them, see
// only their own, and never decide on their own.
func TestStaffAskForAnAdvanceHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	_, omar := f.staff("Omar", 20)
	_, mona := f.staff("Mona", 20)
	first := time.Now().UTC().AddDate(0, 0, 20).Format(time.DateOnly)
	ask := map[string]any{"request_id": uuid.NewString(), "principal": 250, "first_deduction_date": first, "reason": "School fees"}
	require.Equal(t, false, f.call(omar, "getMyLoans", map[string]any{})["can_request"])
	f.refused(omar, "requestMyLoan", ask, http.StatusForbidden)
	f.call(flowApprover, "updateHRSettings", map[string]any{"staff_loan_requests": true})

	id := f.call(omar, "requestMyLoan", ask)["id"].(string)
	require.Equal(t, true, f.call(omar, "requestMyLoan", ask)["already_done"])
	for field, value := range map[string]any{"principal": 300, "installment_amount": 50, "kind": "loan", "first_deduction_date": time.Now().UTC().AddDate(0, 0, 21).Format(time.DateOnly)} {
		require.Contains(t, f.refused(omar, "requestMyLoan", with(ask, field, value), http.StatusConflict), "other details", field)
	}
	require.Equal(t, 1, f.count(`SELECT count(*) FROM employee_loans WHERE company_id = $1`, f.companyID))
	second := map[string]any{"request_id": uuid.NewString(), "principal": 90, "first_deduction_date": first}
	require.Contains(t, f.refused(omar, "requestMyLoan", second, http.StatusConflict), "waiting")
	mine := f.call(omar, "getMyLoans", map[string]any{})
	require.Equal(t, true, mine["can_request"])
	require.Len(t, mine["loans"], 1)
	require.NotEmpty(t, mine["loans"].([]any)[0].(map[string]any)["created_at"])
	require.Empty(t, f.call(mona, "getMyLoans", map[string]any{})["loans"])
	f.refused(mona, "withdrawMyLoanRequest", map[string]any{"id": id}, http.StatusNotFound)

	f.refused(omar, "approveEmployeeLoan", map[string]any{"id": id}, http.StatusForbidden)
	f.call(flowApprover, "approveEmployeeLoan", map[string]any{"id": id})
	f.refused(omar, "withdrawMyLoanRequest", map[string]any{"id": id}, http.StatusConflict)
	f.call(flowRunner, "payOutEmployeeLoan", map[string]any{"id": id, "payment_method": "cash", "payment_account_id": f.account("1000")})
	loan := f.call(omar, "getMyLoans", map[string]any{})["loans"].([]any)[0].(map[string]any)
	require.Equal(t, "active", loan["status"])
	require.EqualValues(t, 250, loan["outstanding"])
	require.Equal(t, first, loan["next_deduction_date"])
	require.EqualValues(t, 250, loan["next_deduction_amount"])
	// Nor do they forgive, undo or put off their own.
	f.refused(omar, "writeOffEmployeeLoan", map[string]any{"id": id, "reason": "gift"}, http.StatusForbidden)
	f.refused(omar, "cancelEmployeeLoan", map[string]any{"id": id, "reason": "gift"}, http.StatusForbidden)
	f.refused(omar, "rescheduleEmployeeLoan", map[string]any{"id": id, "installment_amount": 1, "next_deduction_date": first}, http.StatusForbidden)

	again := f.call(omar, "requestMyLoan", second)["id"].(string)
	require.Equal(t, "cancelled", f.call(omar, "withdrawMyLoanRequest", map[string]any{"id": again})["status"])
}
