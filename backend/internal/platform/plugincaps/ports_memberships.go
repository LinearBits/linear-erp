package plugincaps

import "context"

// CapMembershipTiers is memberships' side of what a customer's points earn.
const CapMembershipTiers = "memberships.tiers"

// MembershipTiersPort moves members up the tier ladder.
type MembershipTiersPort interface {
	// CustomerPointsChanged looks at the customer's membership after their
	// loyalty points moved, once the caller's transaction has committed: a
	// membership that cannot be moved never undoes the points.
	CustomerPointsChanged(ctx context.Context, tenantID, companyID, customerID string)
}
