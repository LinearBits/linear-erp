package types

// Statutory codes of a salary component (salary_components.statutory_code):
// which scheme it belongs to by law. The employee's share is a deduction and
// the employer's an employer contribution, both with the same code.
var StatutoryCodes = []string{"social_insurance", "pension", "health_insurance", "unemployment_insurance", "other"}

// Kinds of a register column: what its amounts do to the payslip.
const (
	RegisterPay       = "pay"       // adds to gross pay
	RegisterPayCut    = "pay_cut"   // taken off gross pay
	RegisterDeduction = "deduction" // withheld from gross pay
	RegisterEmployer  = "employer"  // paid by the employer on top
)

// PayrollRegisterRequest asks for the register of a stretch of periods, or of
// one run (calculated ones too, to check it before it is approved).
type PayrollRegisterRequest struct {
	// PeriodFrom and PeriodTo (YYYY-MM-DD) hold the last day of the pay periods
	// to list.
	PeriodFrom   string `json:"period_from,omitempty"`
	PeriodTo     string `json:"period_to,omitempty"`
	PayrollRunID string `json:"payroll_run_id,omitempty"`
}

// PayrollRegister is every employee's pay of the periods, one column per
// salary component, taken from the stored payslips.
type PayrollRegister struct {
	PeriodFrom string                    `json:"period_from"`
	PeriodTo   string                    `json:"period_to"`
	Currency   string                    `json:"currency"`
	Columns    []PayrollRegisterColumn   `json:"columns"`
	Employees  []PayrollRegisterEmployee `json:"employees"`
	Totals     PayTotals                 `json:"totals"`
	// Statutory are the shares of each scheme, by statutory code.
	Statutory []PayrollRegisterScheme `json:"statutory"`
	// Owed is what the payslips made the company owe, by liability: what
	// approving their runs added to it.
	Owed map[string]float64   `json:"owed"`
	Runs []PayrollRegisterRun `json:"runs"`
	// Differences say where the payslips do not agree with their runs or with
	// their own breakdown. Empty when the register can be filed as it is.
	Differences []string `json:"differences"`
}

// PayrollRegisterColumn is a salary component, or another part of pay.
type PayrollRegisterColumn struct {
	Key           string  `json:"key"`
	Label         string  `json:"label"`
	Kind          string  `json:"kind"`
	ComponentID   string  `json:"component_id,omitempty"`
	StatutoryCode string  `json:"statutory_code,omitempty"`
	Total         float64 `json:"total"`
}

// PayrollRegisterEmployee is one employee's row. Amounts is keyed by column.
type PayrollRegisterEmployee struct {
	EmployeeID           string             `json:"employee_id"`
	EmployeeName         string             `json:"employee_name"`
	EmployeeNumber       string             `json:"employee_number"`
	TaxID                string             `json:"tax_id"`
	SocialSecurityNumber string             `json:"social_security_number"`
	Nationality          string             `json:"nationality"`
	HireDate             string             `json:"hire_date"`
	LastDay              string             `json:"last_day,omitempty"`
	Payslips             int                `json:"payslips"`
	Totals               PayTotals          `json:"totals"`
	Amounts              map[string]float64 `json:"amounts"`
	// Missing are the numbers an authority will ask for: tax_id when tax was
	// withheld, social_security_number when a scheme was paid into.
	Missing []string `json:"missing,omitempty"`
}

// PayrollRegisterScheme is what the employees and the employer paid into a
// scheme.
type PayrollRegisterScheme struct {
	Code     string  `json:"code"`
	Employee float64 `json:"employee"`
	Employer float64 `json:"employer"`
}

// PayrollRegisterRun is a payroll run the register holds the payslips of.
type PayrollRegisterRun struct {
	ID          string `json:"id"`
	RunNumber   string `json:"run_number"`
	RunType     string `json:"run_type"`
	Status      string `json:"status"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
	PayDate     string `json:"pay_date"`
}
