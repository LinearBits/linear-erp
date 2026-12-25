package plugincaps

import "context"

// Admissions (ticketing) and bookings are sold two ways: rung up at the till
// as a sale line, or billed on a sales invoice (a direct invoice, an invoiced
// sales order, the box office or a completed booking). A membership is sold
// and renewed on a sales invoice. The documents call
// the same source billing ports in their own transaction, so each unit of a
// line is fulfilled once: a ticket records the sale or invoice line unit it
// was issued for, and a booking the one sale or invoice that billed it.
const (
	CapTicketBilling  = "ticketing.source_billing"
	CapBookingBilling = "bookings.source_billing"

	CapMembershipBilling = "memberships.source_billing"
)

// Billing source document types.
const (
	BillingSourceSale    = "sale"
	BillingSourceInvoice = "invoice"
)

// BillingSource is the document that bills: a till sale or a sales invoice.
type BillingSource struct {
	Type       string
	ID         string
	Number     string
	CustomerID string
	Currency   string
	// Replay marks a till sale taken offline and replayed later: the
	// customer has paid, so its tickets issue even past the event's capacity
	// or sales window.
	Replay bool
}

// BillingLine is one line of the source document. A line names what it bills
// (TicketTypeID, AppointmentID, MembershipPeriodID) or sells a product a
// ticket type is sold as.
type BillingLine struct {
	Line               int
	ProductID          string
	TicketTypeID       string
	AppointmentID      string
	MembershipPeriodID string
	Quantity           float64
	// UnitNet is the line's net amount per unit, before tax.
	UnitNet float64
	// NoStock is a line that asks to leave its product in stock: only the fee
	// of a cancelled or missed booking may.
	NoStock bool
}

// BilledItem is a ticket or booking a source line billed.
type BilledItem struct {
	ID           string `json:"id"`
	Code         string `json:"code,omitempty"`
	Name         string `json:"name,omitempty"`
	TicketTypeID string `json:"ticket_type_id,omitempty"`
	EventID      string `json:"event_id,omitempty"`
	Line         int    `json:"line"`
}

// BillingReversal takes units of a source back: a till return, a credit note
// or a void.
type BillingReversal struct {
	// Line names the source line; nil takes from every line (of ProductID,
	// when set).
	Line      *int
	ProductID string
	// AppointmentID is the booking the reversed line billed, if any.
	AppointmentID string
	// MembershipPeriodID is the membership period the reversed line billed, if
	// any.
	MembershipPeriodID string
	// Quantity is how many units; 0 takes every unit.
	Quantity float64
	// Net is what a credit note line gives back, before tax: a line may be
	// credited in part. 0 when the whole document is taken back.
	Net float64
	// Left is what of a booking's line stands once this is done: credited in
	// part, the booking stays billed.
	Left   float64
	Reason string
	// Ref names the return, credit note or void that took the units back.
	Ref string
}

// SourceBillingPort is one app's side of billing admissions or bookings.
type SourceBillingPort interface {
	// BillSource fulfils the lines this app sells, once per unit; a repeat
	// call returns what it fulfilled before.
	BillSource(ctx context.Context, src BillingSource, lines []BillingLine) ([]BilledItem, error)
	// ReverseSource takes units back. It refuses a unit already used (a
	// checked-in ticket).
	ReverseSource(ctx context.Context, src BillingSource, rev BillingReversal) error
	// UndoReversal puts back what ReverseSource took under rev.Ref (a voided
	// credit note), or refuses when that cannot be done.
	UndoReversal(ctx context.Context, src BillingSource, rev BillingReversal) error
}

// SourceLinePricer is a source billing port whose lines carry a price of
// their own: a booking is charged on the till what its invoice would bill,
// not its product's catalog price.
type SourceLinePricer interface {
	// LineUnitPrice is line's unit price; ok is false when it has none.
	LineUnitPrice(ctx context.Context, line BillingLine) (price float64, ok bool, err error)
}
