package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/einvoice"
)

// EInvoiceRequest names an issued sales invoice or credit note.
type EInvoiceRequest struct {
	InvoiceID string `json:"invoice_id"`
}

// MakeEInvoiceRequest makes the invoice's electronic form. Without Again the
// one there is stays.
type MakeEInvoiceRequest struct {
	InvoiceID string `json:"invoice_id"`
	// Again replaces it by one with today's company, customer and product
	// details.
	Again bool `json:"again,omitempty"`
}

// EInvoice is where the electronic form of an invoice stands.
type EInvoice struct {
	// State is blank while none was made.
	State    string     `json:"state"`
	Provider string     `json:"provider,omitempty"`
	MadeAt   *time.Time `json:"made_at,omitempty"`
	// Reference and Messages are what the provider answered.
	Reference string   `json:"reference,omitempty"`
	Messages  []string `json:"messages,omitempty"`
	// Changed says one made now would differ from the one there is.
	Changed bool `json:"changed,omitempty"`
	// Problems are what is missing; one that blocks has to be put right first.
	Problems []einvoice.Problem `json:"problems"`
	CanMake  bool               `json:"can_make"`
	// Reason is why it cannot be made or downloaded, when no problem says so.
	Reason string `json:"reason,omitempty"`
}

// EInvoiceRecord is a kept electronic invoice.
type EInvoiceRecord struct {
	ID, TenantID, CompanyID string
	InvoiceID, CustomerID   string
	DocumentType, Number    string
	Date                    time.Time
	Provider, State         string
	Content, Hash           string
	Reference               string
	Messages                []string
	MadeByID                string
	CreatedAt               time.Time
}
