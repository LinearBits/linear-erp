package plugincaps

import "context"

// LoyaltyPointsPort is the canonical loyalty earn/redeem writer (loyalty_accounts).
type LoyaltyPointsPort interface {
	AwardPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	RedeemPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	// ReverseSale undoes the points a sale earned and gives back the points it
	// redeemed, and blocks a later earn for that sale. Idempotent.
	ReverseSale(ctx context.Context, tenantID, companyID, customerID, saleID string) error
	// RestoreReturnPoints gives back up to points of what the sale redeemed,
	// for a return refunding its loyalty tender as points. Recorded as a
	// return restore, never as earned (no tier progress); capped by what the
	// sale redeemed; idempotent per return. Reports the points given back.
	RestoreReturnPoints(ctx context.Context, tenantID, companyID, customerID, saleID, returnID string, points float64) (float64, error)
	// QuoteEarn is what earnable (a sale's pre-tax, post-discount value paid
	// with earning tenders) earns the customer: the one earn rule, used by the
	// till's preview and by the award itself.
	QuoteEarn(ctx context.Context, tenantID, companyID, customerID string, earnable float64, channel string) (LoyaltyEarnQuote, error)
}

// LoyaltyEarnQuote is the points an amount earns and how they were reached.
type LoyaltyEarnQuote struct {
	Points     float64 // earnable × Rate × Multiplier, four decimals
	Rate       float64 // the company's active program points_per_unit (0: no program)
	Multiplier float64
	Tier       string
	Balance    float64 // the customer's current points
}
