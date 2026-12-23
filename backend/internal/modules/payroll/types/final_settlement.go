package types

// EntityFinalSettlement is what somebody who leaves is owed besides their last
// salary (final_settlements) and EntityFinalSettlementLine what it is made of
// (final_settlement_lines).
const (
	EntityFinalSettlement     = "FinalSettlement"
	EntityFinalSettlementLine = "FinalSettlementLine"
)

// Settlement statuses (final_settlements.status).
const (
	SettlementDraft     = "draft"
	SettlementApproved  = "approved"
	SettlementCancelled = "cancelled"
)

// Settlement lines (final_settlement_lines.line_type). Leave and end of service
// are worked out; the others are written by whoever prepares it.
const (
	SettlementLeave          = "leave"
	SettlementEndOfService   = "end_of_service"
	SettlementOtherPay       = "other_pay"
	SettlementEquipment      = "equipment"
	SettlementOtherDeduction = "other_deduction"
)

// PayItemSourceSettlement is a line of a final settlement; the source id is the
// settlement. Only the settlement's own functions change it.
const PayItemSourceSettlement = "final_settlement"

// PrepareSettlementRequest works out an employee's settlement and saves it as
// a draft, in place of the draft they have. Lines are what the company adds by
// hand.
type PrepareSettlementRequest struct {
	EmployeeID string                `json:"employee_id"`
	Lines      []SettlementLineInput `json:"lines,omitempty"`
	Notes      string                `json:"notes,omitempty"`
}

// SettlementLineInput is a line typed by a person: other pay, equipment that
// was not returned, or another deduction.
type SettlementLineInput struct {
	Type   string  `json:"line_type"`
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	// Taxable is an other pay that is taxed (nil: it is), or a deduction taken
	// before tax (nil: it is not).
	Taxable *bool  `json:"is_taxable,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// SettlementRequest names a settlement by its id, or an employee's live one.
type SettlementRequest struct {
	ID         string `json:"id,omitempty"`
	EmployeeID string `json:"employee_id,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// SettlementLine is one line of a settlement.
type SettlementLine struct {
	Type        string  `json:"line_type"`
	Name        string  `json:"name"`
	Detail      string  `json:"detail,omitempty"`
	Amount      float64 `json:"amount"`
	Taxable     bool    `json:"is_taxable"`
	Deduction   bool    `json:"deduction"`
	LeaveTypeID string  `json:"leave_type_id,omitempty"`
	LeaveYear   int     `json:"leave_year,omitempty"`
	Days        float64 `json:"days,omitempty"`
}

// Settlement is a settlement with its lines and where it stands.
type Settlement struct {
	ID              string           `json:"id"`
	EmployeeID      string           `json:"employee_id"`
	EmployeeName    string           `json:"employee_name"`
	EmployeeNumber  string           `json:"employee_number"`
	JobTitle        string           `json:"job_title"`
	ServiceStart    string           `json:"service_start"`
	LastDay         string           `json:"last_day"`
	LeavingAs       string           `json:"leaving_as"`
	Status          string           `json:"status"`
	ServiceYears    float64          `json:"service_years"`
	MonthPay        float64          `json:"month_pay"`
	DayPay          float64          `json:"day_pay"`
	Currency        string           `json:"currency"`
	Lines           []SettlementLine `json:"lines"`
	TotalPay        float64          `json:"total_pay"`
	TotalDeductions float64          `json:"total_deductions"`
	Notes           string           `json:"notes,omitempty"`
	PreparedBy      string           `json:"prepared_by"`
	PreparedAt      string           `json:"prepared_at"`
	ApprovedBy      string           `json:"approved_by,omitempty"`
	ApprovedAt      string           `json:"approved_at,omitempty"`
	CancelledAt     string           `json:"cancelled_at,omitempty"`
	CancelReason    string           `json:"cancel_reason,omitempty"`
	// Runs are the payroll runs that took its lines, and Waiting how many
	// lines no run has taken yet.
	Runs    []SettlementRun `json:"runs"`
	Waiting int             `json:"waiting"`
	// LoansOwed is what is still owed on loans and advances: the final pay run
	// takes it off the same payslip.
	LoansOwed float64 `json:"loans_owed"`
	// CommissionOwed is approved commission not paid yet, and
	// CommissionWithPayroll whether the final pay run pays it.
	CommissionOwed        float64 `json:"commission_owed"`
	CommissionWithPayroll bool    `json:"commission_with_payroll"`
	// Changed says the employee's dates are no longer the ones it was worked
	// out for.
	Changed bool `json:"changed,omitempty"`
}

// SettlementRun is a payroll run that pays lines of a settlement.
type SettlementRun struct {
	ID        string `json:"id"`
	RunNumber string `json:"run_number"`
	Status    string `json:"status"`
	PayslipID string `json:"payslip_id"`
}

// SettlementAnswer is an employee's live settlement, or none and why one cannot
// be prepared yet (Blocked).
type SettlementAnswer struct {
	Settlement *Settlement `json:"settlement"`
	Blocked    string      `json:"blocked,omitempty"`
}

// SettlementResult reports a settlement after a step.
type SettlementResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// AlreadyDone: the step was recorded before; nothing changed.
	AlreadyDone bool `json:"already_done,omitempty"`
}
