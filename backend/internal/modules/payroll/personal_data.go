package payroll

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what pay keeps about an employee. A payslip stays as it was issued until the time the law asks for is over.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "payslips", Of: pluginkit.PersonEmployee, Label: "Payslips",
		Document:      "period_end",
		Names:         []string{"employee_name"},
		ClearWithName: []string{"notes"},
	},
	{
		Table: "payroll_pay_items", Of: pluginkit.PersonEmployee, Label: "Bonuses and deductions",
		Clear: []string{"reason"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.status IN ('draft', 'approved')", Reason: "Bonuses or deductions not paid yet: %d. Pay or cancel them first."},
		},
	},
	{
		Table: "employee_loans", Of: pluginkit.PersonEmployee, Label: "Loans and advances",
		Clear:    []string{"reason", "decision_note"},
		Internal: []string{"decision_note"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.deleted_at IS NULL AND t.status IN ('requested', 'approved', 'active')", Reason: "Loans or advances still open: %d. Settle or write them off first."},
		},
	},
	{
		Table: "employee_salary_components", Of: pluginkit.PersonEmployee, Label: "Pay components",
		Clear:    []string{"notes"},
		Internal: []string{"notes"},
	},
	{
		Table: "final_settlements", Of: pluginkit.PersonEmployee, Label: "Final pay",
		Clear: []string{"notes", "cancel_reason"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.status = 'draft'", Reason: "Final pay not approved yet. Approve or cancel it first."},
		},
	},
	{
		Table: "final_settlement_lines", Of: pluginkit.PersonEmployee, Label: "Lines of the final pay",
		Where: "t.settlement_id IN (SELECT f.id FROM final_settlements f WHERE f.tenant_id = $1 AND f.employee_id = $2)",
	},
}
