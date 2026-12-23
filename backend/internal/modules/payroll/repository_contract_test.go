package payroll_test

import (
	"testing"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
)

// TestPayrollEntityRepositoryMapping asserts entity→table mapping used by the
// shared entity repository / CRUD surface for payroll tenant enablement.
func TestPayrollEntityRepositoryMapping(t *testing.T) {
	spec := payrolltypes.PluginSpec()
	want := map[string]string{
		payrolltypes.EntityPayrollRun:        "payroll_runs",
		payrolltypes.EntityPayslip:           "payslips",
		payrolltypes.EntityPayslipLine:       "payslip_lines",
		payrolltypes.EntityPayrollLeaveDay:   "payroll_leave_days",
		payrolltypes.EntityPayrollLiability:  "payroll_liabilities",
		payrolltypes.EntityPayrollRemittance: "payroll_remittances",
		payrolltypes.EntitySalaryComponent:   "salary_components",
		payrolltypes.EntityPayrollTaxBracket: "payroll_tax_brackets",
		payrolltypes.EntityPayrollPayItem:    "payroll_pay_items",
		payrolltypes.EntityPayrollPaidDay:    "payroll_paid_days",
		payrolltypes.EntityPayrollPayment:    "payroll_payments",
		payrolltypes.EntityEmployeeLoan:      "employee_loans",
		payrolltypes.EntityEmployeeLoanEntry: "employee_loan_entries",

		payrolltypes.EntityFinalSettlement:     "final_settlements",
		payrolltypes.EntityFinalSettlementLine: "final_settlement_lines",

		payrolltypes.EntityEmployeeSalaryComponent: "employee_salary_components",
	}
	if len(spec.Entities) != len(want) {
		t.Fatalf("entity count=%d, want %d", len(spec.Entities), len(want))
	}
	for _, ent := range spec.Entities {
		table, ok := want[ent.Name]
		if !ok {
			t.Fatalf("unexpected entity %q", ent.Name)
		}
		if ent.Table != table {
			t.Fatalf("entity %s table=%q, want %q", ent.Name, ent.Table, table)
		}
		if ent.Table == "" {
			t.Fatalf("entity %s missing table mapping", ent.Name)
		}
	}
}
