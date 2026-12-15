package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// purchasing.commitments
// ---------------------------------------------------------------------------

// CapPurchasingCommitments is the purchasing module's committed value of
// approved purchase orders not yet received, for budget checks.
const CapPurchasingCommitments = "purchasing.commitments"

// OpenOrderScope selects the company's approved, sent or partially received
// purchase orders dated (approved, else issued, else created) from From to To
// inclusive (an open end when nil), leaving out ExcludeOrderID.
type OpenOrderScope struct {
	TenantID, CompanyID string
	From, To            *time.Time
	ExcludeOrderID      string
}

// OpenOrderCommitment is the open value of the selected order lines in base
// currency. MissingRates counts foreign-currency orders with open value but
// no valid approval exchange rate, whose value is left out.
type OpenOrderCommitment struct {
	Value        float64
	MissingRates int64
}

// PurchasingCommitmentsPort is provided by the purchasing module (owner of
// purchase_orders and purchase_order_items).
type PurchasingCommitmentsPort interface {
	// OpenOrderProductIDs lists the distinct products on the lines of the
	// selected orders.
	OpenOrderProductIDs(ctx context.Context, s OpenOrderScope) ([]string, error)
	// OpenOrderCommitment is the value not yet received of the selected
	// orders' lines for productIDs, and of their lines without a product when
	// includeUnlinked is set: each line's open share of its value
	// (quantity x price less line discount), less the order's header discount
	// in proportion, at the order's approval rate when foreign.
	OpenOrderCommitment(ctx context.Context, s OpenOrderScope, productIDs []string, includeUnlinked bool) (OpenOrderCommitment, error)
}
