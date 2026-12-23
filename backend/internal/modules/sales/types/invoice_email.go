package types

import "time"

// Where an invoice's email to its customer stands.
const (
	InvoiceEmailQueued  = "queued"
	InvoiceEmailSending = "sending"
	InvoiceEmailSent    = "sent"
	InvoiceEmailFailed  = "failed"
)

// InvoiceEmail is an invoice's email to its customer. There is one per
// invoice.
type InvoiceEmail struct {
	InvoiceID     string     `json:"invoice_id"`
	State         string     `json:"state"`
	SentTo        string     `json:"sent_to,omitempty"`
	SentAt        *time.Time `json:"sent_at,omitempty"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	Problem       string     `json:"problem,omitempty"`
	Attempts      int        `json:"-"`
	NotifyUserID  string     `json:"-"`
}
