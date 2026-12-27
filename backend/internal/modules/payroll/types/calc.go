package types

// Payroll calculation and payslip read models (processPayroll, getMyPayslips,
// getPayrollYearSummary).

type ProcessPayrollRequest struct {
	CompanyID   string `json:"company_id"`
	TenantID    string `json:"tenant_id,omitempty"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
	PayDate     string `json:"pay_date"`
	RunNumber   string `json:"run_number,omitempty"`
	// RunType is regular (blank), off_cycle or final; EmployeeIDs are who a
	// final run pays, and optionally who an off-cycle run is limited to.
	RunType     string   `json:"run_type,omitempty"`
	EmployeeIDs []string `json:"employee_ids,omitempty"`
}

type PayslipPreviewDTO struct {
	EmployeeID   string  `json:"employee_id"`
	EmployeeName string  `json:"employee_name"`
	Base         float64 `json:"base"`
	Earnings     float64 `json:"earnings"`
	Deductions   float64 `json:"deductions"`
	Tax          float64 `json:"tax"`
	Gross        float64 `json:"gross"`
	Net          float64 `json:"net"`
	// UnpaidLeaveDays working days of approved unpaid leave (this period's
	// and earlier ones approved after their run) reduce Base by
	// UnpaidLeaveDeduction; Gross = Base - UnpaidLeaveDeduction + Earnings,
	// where Earnings include refunds of cancelled unpaid leave.
	UnpaidLeaveDays      float64 `json:"unpaid_leave_days,omitempty"`
	UnpaidLeaveDeduction float64 `json:"unpaid_leave_deduction,omitempty"`
	// BenefitPreTax and BenefitPostTax are the employee's benefit
	// contributions (included in Deductions; the pre-tax part is not taxed);
	// EmployerBenefit is the employer's contribution, a payroll cost.
	BenefitPreTax   float64 `json:"benefit_deduction_pre_tax,omitempty"`
	BenefitPostTax  float64 `json:"benefit_deduction_post_tax,omitempty"`
	EmployerBenefit float64 `json:"employer_benefit_contribution,omitempty"`
	// TaxablePay is the pay the payslip taxed (cumulative year-to-date
	// withholding sums it); EmployerContributions are the employer's
	// statutory contributions, a cost on top of gross owed to the authority.
	TaxablePay            float64 `json:"taxable_pay"`
	EmployerContributions float64 `json:"employer_contributions,omitempty"`
	// OneOffTaxable is the part of TaxablePay that comes from pay items: it is
	// taxed once, not spread over the year. CostRecovered and AdvanceRecovered
	// are the deductions that lower payroll cost and that repay an employee's
	// advance, included in Deductions.
	// CommissionPay is the commission in Gross: it was booked as a cost when it
	// was approved.
	CommissionPay    float64 `json:"commission_pay,omitempty"`
	OneOffTaxable    float64 `json:"one_off_taxable,omitempty"`
	CostRecovered    float64 `json:"cost_recovered,omitempty"`
	AdvanceRecovered float64 `json:"advance_recovered,omitempty"`
	// Lines are what the payslip is made of; its totals are their sums.
	Lines []PayslipLineDTO `json:"lines,omitempty"`
	// LeaveDays are the unpaid leave days the payslip deducts and
	// RefundedLeaveDays the earlier deductions (payroll_leave_days ids) it
	// refunds; the run records both with the payslip.
	LeaveDays         []PayrollLeaveDayDTO `json:"-"`
	RefundedLeaveDays []string             `json:"-"`
	// Hourly says how the period was paid; nil when it holds no regular pay.
	Hourly *bool `json:"-"`
	// HourlyRate is what an hour was paid at; nil unless Hourly is true.
	HourlyRate *float64 `json:"-"`
	// SalaryPaidThrough is the last day whose salary the payslip pays; nil when
	// it pays none.
	SalaryPaidThrough *string `json:"-"`
	// PaidDays are the days off the payslip pays and TakenBackDays the earlier
	// ones (payroll_paid_days ids) it takes back.
	PaidDays      []PayrollPaidDayDTO `json:"-"`
	TakenBackDays []string            `json:"-"`
	// PayItems are the pay items the payslip pays or deducts; Carried says
	// which deductions its pay did not cover.
	PayItems []PayItemTakeDTO `json:"-"`
	Carried  []string         `json:"-"`
}

// PayItemTakeDTO is a pay item a payslip takes. An Amount below the item's
// Full amount leaves the rest for a later run.
type PayItemTakeDTO struct {
	ID     string
	Amount float64
	Full   float64
}

// PayrollLeaveDayDTO is a day a payslip deducts from a salary: unpaid leave, an
// absence, or part of it for being late.
type PayrollLeaveDayDTO struct {
	EmployeeID     string
	LeaveRequestID string
	Day            string // YYYY-MM-DD
	Amount         float64
	Reason         string // leave, absence or late
	Minutes        int    // how late
}

// PayrollPaidDayDTO is a day off a payslip pays an hourly employee.
type PayrollPaidDayDTO struct {
	EmployeeID     string
	Kind           string
	LeaveRequestID string
	Day            string // YYYY-MM-DD
	Hours          float64
	Amount         float64
}

// PayslipLineDTO is one part of a payslip: the earned base, unpaid leave, a
// salary component, a benefit contribution or tax (payslip_lines.line_type).
type PayslipLineDTO struct {
	Type        string  `json:"line_type"`
	ComponentID string  `json:"salary_component_id,omitempty"`
	Name        string  `json:"name"`
	Amount      float64 `json:"amount"`
	// Taxable is an earning that is taxed, or a deduction taken before tax
	// (it reduces taxable pay).
	Taxable bool `json:"is_taxable,omitempty"`
}

// SkippedEmployeeDTO records an employee that was excluded from a payroll run
// (e.g. non-numeric salary, computed negative net) so the operator can see who
// was left unpaid instead of silently getting a lower head-count.
type SkippedEmployeeDTO struct {
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	Reason       string `json:"reason"`
}

// ProcessPayrollResponse identifies the run processPayroll created and
// calculated.
type ProcessPayrollResponse struct {
	PayrollRunID string `json:"payroll_run_id"`
	RunNumber    string `json:"run_number"`
	// Status is the run's state after calculation: calculated, or error
	// (the run's notes say why).
	Status string `json:"status"`
}

// MyPayslipsRequest asks for the caller's payslips of a year (0: this year).
type MyPayslipsRequest struct {
	Year int `json:"year,omitempty"`
}

// PayTotals are the money of a payslip or a sum of payslips. Employer
// contributions (benefit and statutory) are a cost on top of gross.
type PayTotals struct {
	Gross                 float64 `json:"gross"`
	Taxable               float64 `json:"taxable"`
	Tax                   float64 `json:"tax"`
	Deductions            float64 `json:"deductions"`
	Net                   float64 `json:"net"`
	EmployerContributions float64 `json:"employer_contributions"`
}

// PayslipSummary is an issued payslip.
type PayslipSummary struct {
	ID           string    `json:"id"`
	PayrollRunID string    `json:"payroll_run_id"`
	EmployeeID   string    `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	PeriodStart  string    `json:"period_start"`
	PeriodEnd    string    `json:"period_end"`
	Status       string    `json:"status"`
	Currency     string    `json:"currency"`
	Totals       PayTotals `json:"totals"`
}

// MyPayslip is one of the caller's payslips with what it is made of.
type MyPayslip struct {
	PayslipSummary
	Lines []PayslipLineDTO `json:"lines"`
}

// MyPayslipsResponse is the caller's payslips of a year and their totals.
type MyPayslipsResponse struct {
	Year       int         `json:"year"`
	Payslips   []MyPayslip `json:"payslips"`
	YearToDate PayTotals   `json:"year_to_date"`
}

// PayrollYearSummaryRequest asks for the payroll totals of a year.
type PayrollYearSummaryRequest struct {
	Year int `json:"year"`
}

// EmployeeYearTotals are an employee's issued payslips of a year, summed.
type EmployeeYearTotals struct {
	EmployeeID   string    `json:"employee_id"`
	EmployeeName string    `json:"employee_name"`
	Payslips     int       `json:"payslips"`
	Totals       PayTotals `json:"totals"`
}

// PayrollYearSummaryResponse is each employee's year and the company's.
type PayrollYearSummaryResponse struct {
	Year      int                  `json:"year"`
	Employees []EmployeeYearTotals `json:"employees"`
	Totals    PayTotals            `json:"totals"`
}
