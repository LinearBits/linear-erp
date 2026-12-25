package plugincaps

import (
	"context"
	"time"
)

// What a customer sees of themselves on the page they open without an account
// (customers' customer page). Each provider answers for the customer it is given
// and leaves out what is not for customers to read: drafts, internal tickets,
// notes between colleagues.
const (
	CapCustomerPapers  = "sales.customer_papers"
	CapCustomerPoints  = "loyalty.customer_points"
	CapCustomerTickets = "tickets.customer_tickets"
)

// CustomerPageRows is how many of each kind a customer's page lists, the newest.
const CustomerPageRows = 50

// CustomerPaper is one document in a customer's list, written as it is printed.
type CustomerPaper struct {
	// Document is what CustomerDocument opens it by, "" when it has no paper of
	// its own.
	Document string `json:"document,omitempty"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Number   string `json:"number"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Total    string `json:"total"`
	// Owed and Due are what is left to pay of an invoice, and by when.
	Owed    string `json:"owed,omitempty"`
	Due     string `json:"due,omitempty"`
	Overdue bool   `json:"overdue,omitempty"`
}

// CustomerPapers are a customer's documents, newest first. Purchases are nil in
// a company without a till.
type CustomerPapers struct {
	Invoices  []CustomerPaper `json:"invoices"`
	Orders    []CustomerPaper `json:"orders"`
	Purchases []CustomerPaper `json:"purchases"`
}

// CustomerPapersPort is provided by sales.
type CustomerPapersPort interface {
	CustomerPapers(ctx context.Context, customerID string) (*CustomerPapers, error)
	// CustomerDocument is an invoice, credit note or sales order as the page of a
	// document's link shows it, or its PDF. One that is not this customer's is
	// not found.
	CustomerDocument(ctx context.Context, customerID, document, id string) (any, error)
	CustomerDocumentPDF(ctx context.Context, customerID, document, id string) (any, error)
	// PayCustomerDocument opens a payment provider's page to pay what is due of
	// one of the customer's invoices and answers with its address; page is the
	// public page the customer comes back to. CustomerDocumentPaid is
	// CustomerDocument once they are back.
	PayCustomerDocument(ctx context.Context, customerID, document, id, page string) (any, error)
	CustomerDocumentPaid(ctx context.Context, customerID, document, id string) (any, error)
}

// CustomerPoints is where a customer stands in the loyalty program.
type CustomerPoints struct {
	Points  float64              `json:"points"`
	Tier    string               `json:"tier,omitempty"`
	Changes []CustomerPointsMove `json:"changes"`
}

// CustomerPointsMove is points earned (above zero) or gone.
type CustomerPointsMove struct {
	At     time.Time `json:"at"`
	Points float64   `json:"points"`
	Why    string    `json:"why"`
}

// CustomerPointsPort is provided by loyalty.
type CustomerPointsPort interface {
	// CustomerPoints is nil for a customer who is not in the program.
	CustomerPoints(ctx context.Context, customerID string) (*CustomerPoints, error)
}

// CustomerTicket is a customer's support ticket. Messages is filled for one
// ticket and left out of a list.
type CustomerTicket struct {
	ID       string                  `json:"id"`
	Number   string                  `json:"number"`
	Subject  string                  `json:"subject"`
	Status   string                  `json:"status"`
	OpenedAt time.Time               `json:"opened_at"`
	Messages []CustomerTicketMessage `json:"messages,omitempty"`
}

// CustomerTicketMessage is an answer the customer was given, or their own.
type CustomerTicketMessage struct {
	At time.Time `json:"at"`
	// Mine is the customer's own message.
	Mine bool   `json:"mine"`
	Text string `json:"text"`
}

// CustomerTicketsPort is provided by tickets.
type CustomerTicketsPort interface {
	CustomerTickets(ctx context.Context, customerID string) ([]CustomerTicket, error)
	// CustomerTicket is one ticket with its messages. One that is not this
	// customer's to read is not found.
	CustomerTicket(ctx context.Context, customerID, id string) (*CustomerTicket, error)
}
