package plugincaps

import "context"

// Customer record capabilities used outside the CRM suite: the public store
// signup checks a customer email, and loyalty keeps the points copy on the
// customer row in step with the loyalty account.
const (
	CapCustomerSignup        = "customers.signup"
	CapCustomerLoyaltyMirror = "customers.loyalty_mirror"
)

// CustomerSignupPort is provided by customers.
type CustomerSignupPort interface {
	// CustomerEmailTaken reports whether a live customer of the company
	// already has email (compared lower-cased; email is lower-case).
	CustomerEmailTaken(ctx context.Context, tenantID, companyID, email string) (bool, error)
}

// CustomerLoyaltyBalance is a loyalty account's totals, copied onto its
// customer (customers.loyalty_points, total_points_earned,
// total_points_redeemed) for customer screens and the POS.
type CustomerLoyaltyBalance struct {
	TenantID      string
	CompanyID     string
	CustomerID    string
	TotalPoints   float64
	TotalEarned   float64
	TotalRedeemed float64
	Tier          string
}

// CustomerLoyaltyMirrorPort is provided by customers.
type CustomerLoyaltyMirrorPort interface {
	// MirrorLoyaltyBalance writes the totals onto the customer. Call it in
	// the transaction that changed the account.
	MirrorLoyaltyBalance(ctx context.Context, balance CustomerLoyaltyBalance) error
}
