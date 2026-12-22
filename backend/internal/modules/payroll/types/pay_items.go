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

// Where a deducted pay item is booked (payroll_pay_items.books_to).
const (
	// PayItemBooksToExpense lowers payroll cost: a penalty, pay taken back.
	PayItemBooksToExpense = "expense"
	// PayItemBooksToWithheld is owed to somebody else until it is remitted.
	PayItemBooksToWithheld = "withheld"
	// PayItemBooksToAdvance repays an advance or loan the employee owes.
	PayItemBooksToAdvance = "employee_advance"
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
