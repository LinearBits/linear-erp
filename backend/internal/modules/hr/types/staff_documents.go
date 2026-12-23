package types

// Entities of the papers kept for an employee.
const (
	EntityEmployeeDocument   = "EmployeeDocument"
	EntityEmploymentContract = "EmploymentContract"
)

// Statuses of an employee document: waiting to be checked against the paper,
// checked, or sent back with a reason.
const (
	DocumentPending  = "pending"
	DocumentVerified = "verified"
	DocumentRejected = "rejected"
)

// Kinds of a date that comes up for an employee.
const (
	StaffDateDocument  = "document"
	StaffDateContract  = "contract"
	StaffDateProbation = "probation"
	StaffDateTraining  = "training"
)

// DecideEmployeeDocumentRequest checks a document against the paper.
type DecideEmployeeDocumentRequest struct {
	ID string `json:"id"`
	// Version is the version the reviewer looked at; a document changed since
	// is not decided.
	Version int64 `json:"version,omitempty"`
	// Reason says what is wrong with a document that is sent back.
	Reason string `json:"reason,omitempty"`
}

// EmployeeDocumentDecision is a document after it was checked.
type EmployeeDocumentDecision struct {
	ID              string `json:"id"`
	Status          string `json:"status"`
	RejectionReason string `json:"rejection_reason,omitempty"`
}

// StaffDatesRequest asks for the dates that come up.
type StaffDatesRequest struct {
	// WithinDays is how many days ahead to look (60 when absent, 366 at most).
	WithinDays int `json:"within_days,omitempty"`
	// EmployeeID limits the list to one employee.
	EmployeeID string `json:"employee_id,omitempty"`
}

// StaffDate is a date that comes up, or passed and was not dealt with: a
// document that runs out, a contract or probation period that ends, a training
// certificate to renew.
type StaffDate struct {
	Kind         string `json:"kind"`
	RecordID     string `json:"record_id"`
	EmployeeID   string `json:"employee_id"`
	EmployeeName string `json:"employee_name"`
	// What is the document or contract type, or the course.
	What     string `json:"what"`
	DueOn    string `json:"due_on"`
	DaysLeft int    `json:"days_left"`

	UserID string `json:"-"`
}

// StaffDatesResponse is the answer to StaffDatesRequest, soonest first.
type StaffDatesResponse struct {
	Today string      `json:"today"`
	Dates []StaffDate `json:"dates"`
}
