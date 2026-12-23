//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Whoever runs payroll is on it too: they record what others paid back and
// whose transfer came back, never that they did so themselves.
func TestPayrollStaffDoNotSettleTheirOwnMoneyHTTP(t *testing.T) {
	f := newPayrollFlow(t)
	clerk, clerkUser := f.staff("Clerk", 0)
	f.exec(`UPDATE employees SET salary_type = 'monthly', salary = 1000, bank_account_number = '111' WHERE id = $1`, clerk)
	hana := f.employee("Hana", map[string]any{"salary": 1000, "bank_account_number": "222"})

	t.Run("a loan paid back", func(t *testing.T) {
		repaid := func(id string) map[string]any {
			return map[string]any{"id": id, "repayment_id": uuid.NewString(), "amount": 100, "payment_method": "cash", "payment_account_id": f.account("1000"), "payment_date": "2026-06-20"}
		}
		own, hers := f.lent(clerk, 300, 100, "2026-07-31", "2026-06-10"), f.lent(hana, 300, 100, "2026-07-31", "2026-06-10")
		require.Contains(t, f.refused(clerkUser, "recordEmployeeLoanRepayment", repaid(own), http.StatusForbidden), "someone else")
		require.EqualValues(t, 300, f.storedLoan(own)["outstanding"])
		require.EqualValues(t, 200, f.call(clerkUser, "recordEmployeeLoanRepayment", repaid(hers))["outstanding"])
		require.EqualValues(t, 200, f.call(flowRunner, "recordEmployeeLoanRepayment", repaid(own))["outstanding"])
	})

	t.Run("a salary that came back", func(t *testing.T) {
		run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30", "pay_date": "2026-06-30"})
		f.approveRun(run["id"])
		f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": run["id"], "payment_date": "2026-06-30"})
		back := func(employee string) map[string]any {
			return map[string]any{"payslip_id": f.slip(run["id"], employee)["id"], "return_id": uuid.NewString(), "reason": "account closed", "return_date": "2026-07-02"}
		}
		require.Contains(t, f.refused(clerkUser, "markPayslipPaymentFailed", back(clerk), http.StatusForbidden), "someone else")
		require.Equal(t, "paid", f.slip(run["id"], clerk)["status"])
		f.call(clerkUser, "markPayslipPaymentFailed", back(hana))
		f.call(flowRunner, "markPayslipPaymentFailed", back(clerk))
	})

	t.Run("pay items from a file", func(t *testing.T) {
		f.exec(`UPDATE employees SET employee_number = 'E-9' WHERE id = $1`, hana)
		f.call(clerkUser, "importPayrollPayItems", map[string]any{"import_id": uuid.NewString(), "rows": []map[string]any{
			{"employee": "e-9", "name": "Commission", "amount": 120, "effective_date": "2026-07-10"},
		}})
		id := f.row(`SELECT id FROM payroll_pay_items WHERE company_id = $1 AND name = 'Commission'`, f.companyID)["id"]
		require.Contains(t, f.refused(clerkUser, "approvePayrollPayItems", map[string]any{"id": id}, http.StatusForbidden), "someone other")
		f.call(flowApprover, "approvePayrollPayItems", map[string]any{"id": id})
	})
}
