package plugincaps

import "context"

// CapCustomerSegments is which segments a customer is in, for promotions that
// are for the members of some.
const CapCustomerSegments = "customers.segments"

// CustomerSegmentsPort is provided by customers.
type CustomerSegmentsPort interface {
	// SegmentsOf are the ids of the company's active segments the customer was a
	// member of when they were last worked out.
	SegmentsOf(ctx context.Context, customerID string) ([]string, error)
}
