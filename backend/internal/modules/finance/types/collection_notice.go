package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Collection notice states. A notice still "sending" long after it was written
// was cut off mid-send: whether the email left is not known.
const (
	NoticeSending = "sending"
	NoticeSent    = "sent"
	NoticeFailed  = "failed"
)

// CollectionNotice is one reminder emailed to a customer about late payment.
type CollectionNotice struct {
	ID              string   `json:"id"`
	TenantID        string   `json:"-"`
	CompanyID       string   `json:"-"`
	CustomerID      string   `json:"customer_id"`
	Stage           string   `json:"stage"`
	OldestInvoiceID string   `json:"oldest_invoice_id"`
	InvoiceIDs      []string `json:"invoice_ids"`
	DaysOverdue     int      `json:"days_overdue"`
	Amount          float64  `json:"amount"`
	ToEmail         string   `json:"to_email"`
	// NotDelivered are the addresses a sent notice did not reach. It is said
	// once, in answer to the send.
	NotDelivered string     `json:"not_delivered,omitempty"`
	Subject      string     `json:"subject"`
	Message      string     `json:"message"`
	Automatic    bool       `json:"automatic"`
	Status       string     `json:"status"`
	DedupeKey    string     `json:"-"`
	Attempts     int        `json:"attempts"`
	SentAt       *time.Time `json:"sent_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CreatedByID  string     `json:"-"`
}

// CollectionNoticeRequest is the payload of previewCollectionNotice (customer
// and stage) and sendCollectionNotice. An empty stage is the one the customer
// has reached, an empty address the customer's own, and an empty subject or
// message the company's wording for the stage.
type CollectionNoticeRequest struct {
	CustomerID string `json:"customer_id"`
	Stage      string `json:"stage"`
	To         string `json:"to"`
	Subject    string `json:"subject"`
	Message    string `json:"message"`
}

// CollectionNoticeInvoice is an invoice a reminder asks for.
type CollectionNoticeInvoice struct {
	ID          string  `json:"id"`
	Number      string  `json:"number"`
	Due         string  `json:"due"`
	DaysOverdue int     `json:"days_overdue"`
	Amount      float64 `json:"amount"`
}

// CollectionNoticeTotal is what is past due in one currency.
type CollectionNoticeTotal struct {
	Currency string                    `json:"currency"`
	Decimals int                       `json:"decimals"`
	Overdue  float64                   `json:"overdue"`
	Credits  float64                   `json:"credits"`
	Invoices []CollectionNoticeInvoice `json:"invoices"`
}

// CollectionNoticeDraft answers previewCollectionNotice: the email as it would
// go out.
type CollectionNoticeDraft struct {
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	// StageReached is the stage the customer's oldest invoice has reached;
	// Stage the one the email is worded for.
	StageReached string                  `json:"stage_reached"`
	Stage        string                  `json:"stage"`
	DaysOverdue  int                     `json:"days_overdue"`
	To           string                  `json:"to"`
	Subject      string                  `json:"subject"`
	Message      string                  `json:"message"`
	Totals       []CollectionNoticeTotal `json:"totals"`
	// EmailReady: this server can send email.
	EmailReady bool `json:"email_ready"`
}

// CollectionContactRequest is the payload of logCollectionContact.
type CollectionContactRequest struct {
	CustomerID   string `json:"customer_id"`
	Channel      string `json:"channel"`
	Outcome      string `json:"outcome"`
	PromisedDate string `json:"promised_date"`
	Note         string `json:"note"`
}

// CollectionHistoryRequest is the payload of getCollectionHistory.
type CollectionHistoryRequest struct {
	CustomerID string `json:"customer_id"`
}

// CollectionHistory is the reminders sent to a customer and the contacts with
// them about late payment, newest first.
type CollectionHistory struct {
	Notices  []CollectionNotice             `json:"notices"`
	Contacts []plugincaps.CollectionContact `json:"contacts"`
}
