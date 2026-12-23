package einvoice

import "context"

// The states of an electronic invoice. A withdrawn one was made again since, or
// its invoice was cancelled.
const (
	Ready     = "ready"
	Submitted = "submitted"
	Accepted  = "accepted"
	Rejected  = "rejected"
	Withdrawn = "withdrawn"
)

// Made is a finished electronic invoice, as a provider gets it. ID stays the
// same when the same one is handed over again.
type Made struct {
	ID, Number string
	XML        []byte
}

// Result is where a provider says the document stands: ready while it is only
// kept here, submitted, accepted or rejected once it went to somebody.
type Result struct {
	State string
	// Reference is the provider's own name for it.
	Reference string
	// Messages are what it was told, in words for the person who sent it.
	Messages []string
}

// Provider takes finished electronic invoices to whoever they are for.
type Provider interface {
	ID() string
	// Check adds what the provider needs beyond the document's own Check.
	Check(d *Document) []Problem
	// HandOver gives the document on. It is not called inside a transaction.
	HandOver(ctx context.Context, made Made) (Result, error)
}

// Download is the provider of a company that passes its electronic invoices on
// itself: it keeps them ready to download and email, and sends them nowhere.
type Download struct{}

func (Download) ID() string { return "download" }

func (Download) Check(*Document) []Problem { return nil }

func (Download) HandOver(context.Context, Made) (Result, error) { return Result{State: Ready}, nil }
