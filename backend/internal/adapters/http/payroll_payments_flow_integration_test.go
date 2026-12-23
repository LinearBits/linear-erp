//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// account is the id of a chart account by its code in the standard chart.
func (f *payrollFlow) account(code string) string {
	f.t.Helper()
	return f.row(`SELECT id FROM chart_of_accounts WHERE company_id = $1 AND account_code LIKE '%' || $2`, f.companyID, code)["id"].(string)
}

// journalDate is the day a posting is dated.
func (f *payrollFlow) journalDate(key string) string {
	f.t.Helper()
	return f.row(`SELECT journal_date::text AS day FROM journals WHERE company_id = $1 AND dedupe_key = $2`, f.companyID, key)["day"].(string)
}

func (f *payrollFlow) runStatus(id any) string {
	f.t.Helper()
	return f.row(`SELECT status FROM payroll_runs WHERE id = $1`, id)["status"].(string)
}

// December's wages paid in January are December's cost. When December is
// closed in the ledger, the approver books them on an open day.
func TestPayrollCostIsBookedInItsPeriodHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	f.employee("Sami", map[string]any{"salary": 3000})
	december := map[string]any{"period_start": "2025-12-01", "period_end": "2025-12-31", "pay_date": "2026-01-05"}
	run := f.run(december)
	require.Equal(t, "2025-12-31", run["accrual_date"])
	f.approveRun(run["id"])
	key := "payroll-run:" + run["id"].(string)
	require.Equal(t, "2025-12-31", f.journalDate(key))
	require.EqualValues(t, 3000, f.journal(key)["6000"])
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": run["id"], "payment_date": "2026-01-05"})
	require.Equal(t, "2026-01-05", f.journalDate("payroll-payment:"+run["id"].(string)))

	f.exec(`INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status) VALUES ($1, $2, $3, 'January 2026', '2026-01-01', '2026-01-31', 'locked')`,
		uuid.NewString(), f.tenantID, f.companyID)
	january := f.run(map[string]any{"period_start": "2026-01-01", "period_end": "2026-01-31", "pay_date": "2026-02-03"})
	approve := map[string]any{"payroll_run_id": january["id"]}
	require.Contains(t, f.refused(flowApprover, "approvePayrollRun", approve, http.StatusUnprocessableEntity), "Change the booking date")
	require.Equal(t, "calculated", f.runStatus(january["id"]))
	move := func(day string) map[string]any {
		return map[string]any{"payroll_run_id": january["id"], "accrual_date": day}
	}
	f.refused(flowApprover, "changePayrollBookingDate", move("2025-12-31"), http.StatusUnprocessableEntity)
	other := uuid.NewString()
	require.Equal(t, http.StatusNotFound, f.serve(f.fns, other, other, flowApprover, http.MethodPost, "/changePayrollBookingDate", move("2026-02-01")).Code)
	f.call(flowApprover, "changePayrollBookingDate", move("2026-02-01"))
	f.call(flowApprover, "approvePayrollRun", approve)
	require.Equal(t, "2026-02-01", f.journalDate("payroll-run:"+january["id"].(string)))
	f.refused(flowApprover, "changePayrollBookingDate", move("2026-02-02"), http.StatusUnprocessableEntity)

	// A run made before payroll kept a booking date is booked on its pay date.
	old := f.run(map[string]any{"period_start": "2026-02-01", "period_end": "2026-02-28", "pay_date": "2026-03-02"})
	f.exec(`UPDATE payroll_runs SET accrual_date = NULL WHERE id = $1`, old["id"])
	f.approveRun(old["id"])
	require.Equal(t, "2026-03-02", f.journalDate("payroll-run:"+old["id"].(string)))
}

// A run is paid in parts, from different accounts, each once; the ledger
// carries what is still owed until the last payslip is paid.
func TestPayPayrollInPartsHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000, "bank_name": "First Bank", "bank_account_number": "111"})
	sami := f.employee("Sami", map[string]any{"salary": 2000, "bank_name": "First Bank", "bank_account_number": "222"})
	mona := f.employee("Mona", map[string]any{"salary": 500})
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	id := run["id"].(string)
	slip := func(employee string) string { return f.slip(id, employee)["id"].(string) }
	part := func(paymentID string, extra map[string]any) map[string]any {
		out := map[string]any{"payroll_run_id": id, "payment_id": paymentID, "payment_date": "2026-06-30"}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	bank, cash := uuid.NewString(), uuid.NewString()
	first := part(bank, map[string]any{"payslip_ids": []string{slip(hana)}, "payment_account_id": f.account("1010"), "payment_method": "bank", "reference": "TRF-1"})
	f.refused(flowRunner, "payPayrollRun", first, http.StatusUnprocessableEntity)
	f.approveRun(id)

	f.refused(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payslip_ids": []string{slip(hana)}}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "payPayrollRun", part(uuid.NewString(), map[string]any{"payslip_ids": []string{uuid.NewString()}}), http.StatusUnprocessableEntity)
	paid := f.call(flowRunner, "payPayrollRun", first)
	require.Equal(t, false, paid["paid"])
	require.Equal(t, "partially_paid", paid["status"])
	require.EqualValues(t, 1000, paid["total_net_pay"])
	require.EqualValues(t, 2, paid["remaining_count"])
	require.EqualValues(t, 2500, paid["remaining_net"])
	require.Equal(t, map[string]float64{"2110": 1000, "1010": -1000}, f.journal("payroll-payment:"+bank))
	stored := f.slip(id, hana)
	require.Equal(t, "paid", stored["status"])
	require.Equal(t, bank, stored["payroll_payment_id"])
	require.Equal(t, "2026-06-30", stored["paid_on"])
	require.Equal(t, "finalized", f.slip(id, sami)["status"])

	// Sent again, the payment is the same one; changed, it is refused.
	require.Equal(t, true, f.call(flowRunner, "payPayrollRun", first)["already_paid"])
	f.refused(flowRunner, "payPayrollRun", part(bank, map[string]any{"payslip_ids": []string{slip(sami)}}), http.StatusConflict)
	f.refused(flowRunner, "payPayrollRun", part(bank, map[string]any{"payment_account_id": f.account("1000")}), http.StatusConflict)
	f.refused(flowRunner, "payPayrollRun", part(uuid.NewString(), map[string]any{"payslip_ids": []string{slip(hana)}}), http.StatusConflict)

	// What is left for the bank; what was sent already, by payment.
	file := f.call(flowRunner, "getPayrollBankFile", map[string]any{"payroll_run_id": id})
	require.Len(t, file["transfers"], 1, "%v", file)
	require.EqualValues(t, 2000, file["total"])
	require.Len(t, file["without_account"], 1)
	file = f.call(flowRunner, "getPayrollBankFile", map[string]any{"payroll_run_id": id, "payment_id": bank})
	require.EqualValues(t, 1000, file["total"])

	// A run partly paid still counts as done for the next period, and is not
	// reversed over the money that left.
	f.refused(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": id, "reason": "x"}, http.StatusUnprocessableEntity)

	// Two people pay the same payslip at once: one payment.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.serve(f.fns, f.tenantID, f.companyID, flowRunner, http.MethodPost, "/payPayrollRun",
				part(uuid.NewString(), map[string]any{"payslip_ids": []string{slip(sami)}, "payment_method": "bank"})).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)

	rest := f.call(flowRunner, "payPayrollRun", part(cash, map[string]any{"payment_account_id": f.account("1000"), "payment_method": "cash"}))
	require.Equal(t, true, rest["paid"])
	require.EqualValues(t, 1, rest["payslip_count"])
	require.Equal(t, "paid", f.runStatus(id))
	require.Equal(t, map[string]float64{"2110": 500, "1000": -500}, f.journal("payroll-payment:"+cash))
	require.EqualValues(t, 0, f.row(`SELECT sum(l.credit - l.debit)::float8 AS owed FROM transaction_ledgers l JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE l.company_id = $1 AND a.account_code LIKE '%2110'`, f.companyID)["owed"])
	// Mona was handed cash: the bank must not pay her again.
	file = f.call(flowRunner, "getPayrollBankFile", map[string]any{"payroll_run_id": id})
	require.EqualValues(t, 3000, file["total"])
	require.Empty(t, file["without_account"])
	require.Equal(t, 3, f.count(`SELECT count(*) FROM payroll_payments WHERE payroll_run_id = $1`, id))
	_ = mona
}

// A transfer the bank refused is owed again and paid another way; the run
// follows its payslips.
func TestPayslipPaymentFailedHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000, "bank_account_number": "111"})
	f.employee("Sami", map[string]any{"salary": 2000, "bank_account_number": "222"})
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	id := run["id"].(string)
	slip := f.slip(id, hana)["id"].(string)
	back := uuid.NewString()
	failed := map[string]any{"payslip_id": slip, "return_id": back, "reason": "account closed", "return_date": "2026-07-02"}
	f.approveRun(id)
	f.refused(flowRunner, "markPayslipPaymentFailed", failed, http.StatusUnprocessableEntity)
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payment_date": "2026-06-30"})
	require.Equal(t, "paid", f.runStatus(id))

	f.refused(flowRunner, "markPayslipPaymentFailed", map[string]any{"payslip_id": slip, "return_id": uuid.NewString()}, http.StatusUnprocessableEntity)
	f.refused(flowRunner, "markPayslipPaymentFailed", map[string]any{"payslip_id": slip, "return_id": uuid.NewString(), "reason": "x", "return_date": "2026-06-29"}, http.StatusUnprocessableEntity)
	other := uuid.NewString()
	require.Equal(t, http.StatusNotFound, f.serve(f.fns, other, other, flowRunner, http.MethodPost, "/markPayslipPaymentFailed", failed).Code)

	out := f.call(flowRunner, "markPayslipPaymentFailed", failed)
	require.Equal(t, "partially_paid", out["run_status"])
	require.EqualValues(t, 1000, out["amount"])
	require.Equal(t, map[string]float64{"1010": 1000, "2110": -1000}, f.journal("payroll-payment-return:"+back))
	require.Equal(t, "2026-07-02", f.journalDate("payroll-payment-return:"+back))
	require.Equal(t, "finalized", f.slip(id, hana)["status"])
	require.Equal(t, true, f.call(flowRunner, "markPayslipPaymentFailed", failed)["already_recorded"])
	f.refused(flowRunner, "markPayslipPaymentFailed", with(failed, "return_date", "2026-07-03"), http.StatusConflict)
	require.Equal(t, 1, f.count(`SELECT count(*) FROM payroll_payments WHERE payroll_run_id = $1 AND kind = 'return' AND reason = 'account closed'`, id))
	f.refused(flowRunner, "markPayslipPaymentFailed", map[string]any{"payslip_id": slip, "return_id": uuid.NewString(), "reason": "again"}, http.StatusConflict)

	again := f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payment_id": uuid.NewString(), "payment_method": "cash", "payment_account_id": f.account("1000"), "payment_date": "2026-07-03"})
	require.Equal(t, true, again["paid"])
	require.EqualValues(t, 1000, again["total_net_pay"])
	require.Equal(t, "paid", f.runStatus(id))

	// A run paid before payments were kept takes its account from the run.
	f.exec(`UPDATE payslips SET payroll_payment_id = NULL WHERE payroll_run_id = $1`, id)
	f.exec(`DELETE FROM payroll_payments WHERE payroll_run_id = $1`, id)
	var last map[string]any
	for _, row := range []string{slip, f.row(`SELECT id FROM payslips WHERE payroll_run_id = $1 AND id <> $2`, id, slip)["id"].(string)} {
		last = f.call(flowRunner, "markPayslipPaymentFailed", map[string]any{"payslip_id": row, "return_id": uuid.NewString(), "reason": "bank closed", "return_date": "2026-07-04"})
	}
	// Every payment came back: the run is only approved, and can be reversed.
	require.Equal(t, "approved", last["run_status"])
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": id, "reason": "start over", "reversal_date": "2026-07-04"})
	require.Equal(t, "cancelled", f.runStatus(id))
}

// Two transfers of a run paid whole before payments were kept come back one
// after the other. The second still comes back to the bank it was paid from,
// although the first was paid again in cash meanwhile.
func TestPaymentsFromBeforeReturnToTheirOwnAccountHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	hana := f.employee("Hana", map[string]any{"salary": 1000})
	sami := f.employee("Sami", map[string]any{"salary": 2000})
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
	id := run["id"].(string)
	f.approveRun(id)
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payment_date": "2026-06-30", "payment_account_id": f.account("1020")})
	f.exec(`UPDATE payslips SET payroll_payment_id = NULL, paid_on = NULL WHERE payroll_run_id = $1`, id)
	f.exec(`DELETE FROM payroll_payments WHERE payroll_run_id = $1`, id)
	back := func(employee, day string) string {
		ret := uuid.NewString()
		f.call(flowRunner, "markPayslipPaymentFailed", map[string]any{
			"payslip_id": f.slip(id, employee)["id"], "return_id": ret, "reason": "account closed", "return_date": day,
		})
		return "payroll-payment-return:" + ret
	}

	require.Equal(t, map[string]float64{"1020": 1000, "2110": -1000}, f.journal(back(hana, "2026-07-02")))
	f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": id, "payment_id": uuid.NewString(), "payment_method": "cash", "payment_account_id": f.account("1000"), "payment_date": "2026-07-10"})
	require.Equal(t, map[string]float64{"1020": 2000, "2110": -2000}, f.journal(back(sami, "2026-07-04")))
}
