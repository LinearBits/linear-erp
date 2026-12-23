package plugincaps

import "context"

// CapBookingRefunds is how bookings gives back part of what a cancelled
// booking was billed: sales credits the invoice line, or returns the till
// sale's.
const CapBookingRefunds = "sales.booking_refunds"

// BilledBooking is the document line that billed a booking.
type BilledBooking struct {
	Number   string // the invoice's or the sale's
	Currency string
	Line     int
	// Net is what the line charged after its own discount, in the way the
	// document's prices are written (with or without tax). Given is what credit
	// notes and returns gave back of it, and Left what they still can: a return
	// that kept a fee gave back less than the line and leaves nothing.
	Net, Given, Left float64
}

// BookingRefund gives back GiveBack of the booking's line.
type BookingRefund struct {
	Source        BillingSource // its Type and ID
	AppointmentID string
	GiveBack      float64
	Reason        string
	// RegisterID and SessionID are the open till a cash refund comes out of.
	RegisterID string
	SessionID  string
}

// BookingRefunded is the credit note or the return that gave it back.
type BookingRefunded struct {
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	Currency string  `json:"currency"`
	Total    float64 `json:"total"` // with tax
}

// BookingRefundsPort is provided by sales.
type BookingRefundsPort interface {
	// BilledBooking finds the line of src that billed the booking; nil when
	// it has none. lock holds the document to the end of the transaction:
	// lock it before the booking, the order a void takes them in.
	BilledBooking(ctx context.Context, src BillingSource, appointmentID string, lock bool) (*BilledBooking, error)
	RefundBooking(ctx context.Context, req BookingRefund) (*BookingRefunded, error)
}
