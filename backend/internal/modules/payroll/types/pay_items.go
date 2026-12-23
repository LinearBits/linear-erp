package types

// Payroll run types (payroll_runs.run_type).
const (
	// RunTypeRegular pays every employee for a pay period; regular runs never
	// overlap.
	RunTypeRegular = "regular"
	// RunTypeOffCycle pays approved pay items only: no salary, hours,
	// components or benefits.
	RunTypeOffCycle = "off_cycle"
	// RunTypeFinal is the last pay of chosen employees who left: everything a
	// regular run pays them, up to their termination date.
	RunTypeFinal = "final"
)

// Pay item kinds (payroll_pay_items.kind).
const (
	PayItemEarning   = "earning"
	PayItemDeduction = "deduction"
)

// Where a pay item is booked (payroll_pay_items.books_to). An earning is a
// payroll cost unless it is commission.
const (
	// PayItemBooksToExpense lowers payroll cost: a penalty, pay taken back.
	PayItemBooksToExpense = "expense"
	// PayItemBooksToWithheld is owed to somebody else until it is remitted.
	PayItemBooksToWithheld = "withheld"
	// PayItemBooksToAdvance repays an advance or loan the employee owes.
	PayItemBooksToAdvance = "employee_advance"
	// PayItemBooksToCommission pays commission owed since it was approved, when
	// it was booked as a cost.
	PayItemBooksToCommission = "commission"
)

// Pay item statuses (payroll_pay_items.status).
const (
	PayItemDraft     = "draft"
	PayItemApproved  = "approved"
	PayItemInRun     = "in_run"
	PayItemCancelled = "cancelled"
)

// Where a pay item came from (payroll_pay_items.source_type). Other modules
// may use their own.
const (
	PayItemSourceManual = "manual"
	PayItemSourceImport = "import"
	// PayItemSourceTimesheet corrects hours a payslip already paid; the source
	// id is the timesheet, and correction_date the day.
	PayItemSourceTimesheet = "timesheet"
	// PayItemSourceCommission is an employee's approved commission, gathered by
	// a run. Its entries (commission_entries.payroll_item_id) name the item.
	PayItemSourceCommission = "commission"
)

// PayItemsRequest approves pay items: one (ID) or several (IDs).
type PayItemsRequest struct {
	ID  string   `json:"id,omitempty"`
	IDs []string `json:"ids,omitempty"`
}

// ApprovePayItemsResult counts the items approved now and those that were
// approved already.
type ApprovePayItemsResult struct {
	Approved        int `json:"approved"`
	AlreadyApproved int `json:"already_approved,omitempty"`
}

// CancelPayItemRequest withdraws a pay item no run has paid yet.
type CancelPayItemRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// CancelPayItemResult reports a cancellation.
type CancelPayItemResult struct {
	Cancelled        bool `json:"cancelled"`
	AlreadyCancelled bool `json:"already_cancelled,omitempty"`
}

// PayItemImportRow is one line of a pay item file. Employee is the
// employee's number, email or full name.
type PayItemImportRow struct {
	Employee      string  `json:"employee"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind,omitempty"`
	Amount        float64 `json:"amount"`
	Taxable       *bool   `json:"is_taxable,omitempty"`
	BooksTo       string  `json:"books_to,omitempty"`
	EffectiveDate string  `json:"effective_date"`
	Reason        string  `json:"reason,omitempty"`
}

// ImportPayItemsRequest creates draft pay items from a file; ImportID (a UUID
// the caller chooses) makes a retry safe.
type ImportPayItemsRequest struct {
	ImportID string             `json:"import_id"`
	Rows     []PayItemImportRow `json:"rows"`
}

// PayItemImportError says what is wrong with a row (1 is the first).
type PayItemImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// ImportPayItemsResult reports an import: every row, or none and why.
type ImportPayItemsResult struct {
	Created         int                  `json:"created"`
	AlreadyImported bool                 `json:"already_imported,omitempty"`
	Errors          []PayItemImportError `json:"errors,omitempty"`
}

// PaidHoursRequest names a day of an approved timesheet.
type PaidHoursRequest struct {
	TimesheetID string `json:"timesheet_id"`
	WorkDate    string `json:"work_date"`
}

// PaidHours is what an employee is paid for a day: the timesheet's hours and
// what pay items corrected since.
type PaidHours struct {
	TimesheetID    string  `json:"timesheet_id"`
	EmployeeID     string  `json:"employee_id"`
	EmployeeName   string  `json:"employee_name"`
	WorkDate       string  `json:"work_date"`
	TimesheetHours float64 `json:"timesheet_hours"`
	CorrectedHours float64 `json:"corrected_hours"`
	Hours          float64 `json:"hours"`
	HourlyRate     float64 `json:"hourly_rate"`
	Currency       string  `json:"currency"`
}

// CorrectPaidHoursRequest says how many hours a paid day really had.
type CorrectPaidHoursRequest struct {
	TimesheetID string  `json:"timesheet_id"`
	WorkDate    string  `json:"work_date"`
	Hours       float64 `json:"hours"`
	Reason      string  `json:"reason"`
}

// CorrectPaidHoursResult is the draft pay item a correction wrote.
type CorrectPaidHoursResult struct {
	PayItemID   string  `json:"pay_item_id"`
	Kind        string  `json:"kind"`
	Amount      float64 `json:"amount"`
	HoursBefore float64 `json:"hours_before"`
	HoursAfter  float64 `json:"hours_after"`
}
