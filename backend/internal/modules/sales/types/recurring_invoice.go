package types

// EntityRecurringInvoice is an invoice that repeats.
const EntityRecurringInvoice = "RecurringInvoice"

// Where a recurring invoice stands. One that has ended stays so.
const (
	RecurringInvoiceActive = "active"
	RecurringInvoicePaused = "paused"
	RecurringInvoiceEnded  = "ended"
)

// MakeInvoiceRecurringRequest repeats an invoice: the same customer, lines and
// terms on a schedule.
type MakeInvoiceRecurringRequest struct {
	InvoiceID string `json:"invoice_id"`
	// Name is what the schedule is called in lists; blank takes the customer's.
	Name string `json:"name,omitempty"`
	// Frequency is weekly, monthly, quarterly or yearly.
	Frequency string `json:"frequency"`
	// NextDate is the day of the first invoice it makes, EndDate the last day
	// one may be made (blank: no end), both YYYY-MM-DD.
	NextDate string `json:"next_date"`
	EndDate  string `json:"end_date,omitempty"`
	// AutoIssue issues each invoice; false leaves them as drafts. Absent is
	// true. AutoEmail emails each issued one to the customer.
	AutoIssue *bool `json:"auto_issue,omitempty"`
	AutoEmail bool  `json:"auto_email,omitempty"`
}

// RecurringInvoiceMade is the schedule MakeInvoiceRecurring made.
type RecurringInvoiceMade struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	NextDate string `json:"next_date"`
}
