package types

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

const (
	EntityLoyaltyProgram = "LoyaltyProgram"
	EntityLoyaltyReward  = "LoyaltyReward"
)

// ErrRedeemNotApplied is returned by RedeemAtomic when the conditional
// deduction matched no row (account missing or insufficient balance), so no
// points were redeemed.
var ErrRedeemNotApplied = errors.New("loyalty: redemption not applied (insufficient balance)")

// ErrInactiveAccount means an account was created inactive while an award
// was preparing its first write.
var ErrInactiveAccount = errors.New("loyalty: account is not active")

type LoyaltyAccount struct {
	store.BaseModel
	CustomerID     string     `json:"customer_id" db:"customer_id"`
	Name           string     `json:"name,omitempty" db:"name"`
	Status         string     `json:"status" db:"status"`
	TotalPoints    float64    `json:"total_points" db:"total_points"`
	Tier           string     `json:"tier" db:"tier"` // e.g., "Silver", "Gold"
	TotalEarned    float64    `json:"total_earned" db:"total_earned"`
	TotalRedeemed  float64    `json:"total_redeemed" db:"total_redeemed"`
	TierID         string     `json:"tier_id,omitempty" db:"tier_id"`
	JoinedAt       *time.Time `json:"joined_at,omitempty" db:"joined_at"`
	RedemptionRate float64    `json:"redemption_rate,omitempty" db:"-"`
}

type LoyaltyLedger struct {
	store.BaseModel
	AccountID       string  `json:"account_id" db:"account_id"`
	CustomerID      string  `json:"customer_id" db:"customer_id"`
	TransactionType string  `json:"transaction_type" db:"transaction_type"` // EARN, REDEEM, RETURN, RETURN_RESTORE, VOID
	Points          float64 `json:"points" db:"points"`                     // Signed movement; a VOID marker can be zero.
	BalanceAfter    float64 `json:"balance_after" db:"balance_after"`
	ReferenceType   string  `json:"reference_type" db:"reference_type"` // e.g., "SALE", "RETURN"
	ReferenceID     string  `json:"reference_id" db:"reference_id"`     // e.g., Order ID
	Notes           string  `json:"notes" db:"notes"`
	TransactionID   string  `json:"transaction_id,omitempty" db:"transaction_id"`
}

type Repository interface {
	GetAccount(ctx context.Context, tenantID, companyID, customerID string) (*LoyaltyAccount, error)
	CreateAccount(ctx context.Context, account *LoyaltyAccount) (string, float64, error)
	// RedeemAtomic deducts points from a customer's account in a single
	// conditional UPDATE that only succeeds when the balance is sufficient,
	// making concurrent/retried redemptions safe against double-spend. It
	// returns the account id and resulting balance, or ErrRedeemNotApplied.
	RedeemAtomic(ctx context.Context, tenantID, companyID, customerID string, points float64) (accountID string, newBalance float64, err error)
	// AwardAtomic credits an existing active account in one statement. The
	// caller creates a missing account; concurrent increments remain atomic.
	// It returns ErrRedeemNotApplied when no active account matched.
	AwardAtomic(ctx context.Context, tenantID, companyID, customerID, newAccountID string, points float64) (accountID string, newBalance float64, err error)
	// RestoreAtomic credits back points previously deducted (e.g. a voided
	// credit note) on any unarchived, non-voided account regardless of status.
	RestoreAtomic(ctx context.Context, tenantID, companyID, customerID string, points float64) (accountID string, newBalance float64, err error)
	// SetTier puts a customer's unarchived account on a tier; tierID names the
	// membership tier it is, when it is one.
	SetTier(ctx context.Context, tenantID, companyID, customerID, tier, tierID string) error
	AddLedgerEntry(ctx context.Context, entry *LoyaltyLedger) error
	// FindLedgerByReference returns an existing ledger entry for the given
	// (tenant, company, customer, transaction type, reference) tuple, or nil if none
	// exists. It is the idempotency lookup that lets RedeemPoints short-circuit a
	// retried redemption for the same logical transaction instead of double-debiting.
	FindLedgerByReference(ctx context.Context, tenantID, companyID, customerID, transactionType, referenceType, referenceID string) (*LoyaltyLedger, error)
	// SumSalePoints totals the EARN and REDEEM points recorded for a sale
	// (reference_type "sale" in any case). Both results are positive.
	SumSalePoints(ctx context.Context, tenantID, companyID, customerID, saleID string) (earned, redeemed float64, err error)
	// SumDocumentPoints totals the EARN and REDEEM points recorded for any
	// reference document (reference_type matched case-insensitively).
	SumDocumentPoints(ctx context.Context, tenantID, companyID, customerID, referenceType, referenceID string) (earned, redeemed float64, err error)
	// ReverseAtomic takes earned points back and returns redeemed points to
	// the account in one UPDATE; the balance never drops below zero. Returns
	// ErrRedeemNotApplied when the customer has no active account.
	ReverseAtomic(ctx context.Context, tenantID, companyID, customerID string, earned, redeemed float64) (accountID string, newBalance float64, err error)
	// GetAccountForUpdate returns the customer's unarchived account row-locked
	// for the surrounding transaction, or nil when there is none.
	GetAccountForUpdate(ctx context.Context, tenantID, companyID, customerID string) (*LoyaltyAccount, error)
	// SumSaleReturnPoints totals what returns of a sale already moved (rows
	// whose transaction_id is the sale): earned points taken back (RETURN) and
	// redeemed points given back (RETURN_RESTORE). Both results are positive.
	SumSaleReturnPoints(ctx context.Context, tenantID, companyID, customerID, saleID string) (reversed, restored float64, err error)
}

type Service interface {
	crud.Service
	Ledgers() crud.Service
	AwardPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	RedeemPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	// MoveToTier puts a customer on the tier the company's own points rule
	// answered. It does nothing for a customer without an active account.
	MoveToTier(ctx context.Context, tenantID, customerID, tier string) error
	// TakeBackPoints corrects points awarded by mistake: they leave the balance
	// and the lifetime earnings (a VOID ledger row). Idempotent per reference.
	TakeBackPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	// ReverseSale undoes a voided sale's earn and redemption and records a VOID
	// ledger row that also stops a late earn for the sale. Idempotent.
	ReverseSale(ctx context.Context, tenantID, customerID, saleID string) error
	// ReverseDocument undoes a voided document's (e.g. invoice) earn and
	// redemption and records a VOID ledger row. Idempotent.
	ReverseDocument(ctx context.Context, tenantID, customerID, referenceType, referenceID, reason string) error
	// ReverseReturn takes back the sale's earned points in proportion to
	// returnedShare (returned value / sale value) and, when restoreRedeemed,
	// gives back the same share of the points the sale redeemed. Idempotent
	// per return.
	ReverseReturn(ctx context.Context, tenantID, customerID, saleID, returnID string, returnedShare float64, restoreRedeemed bool) error
	// ReverseDocumentReturn takes back a document's earned points for a return
	// or credit note. Idempotent per returnRefType/returnID.
	ReverseDocumentReturn(ctx context.Context, tenantID, customerID, documentRefType, documentID, returnRefType, returnID string, returnedShare float64, restoreRedeemed bool) error
	// RestoreVoidedCreditNotePoints restores earned points taken back by a
	// credit note that was later voided or cancelled. Idempotent per creditNoteID.
	RestoreVoidedCreditNotePoints(ctx context.Context, tenantID, customerID, invoiceID, creditNoteID string) error
	// RestoreReturnPoints gives back points the sale redeemed as a tender for
	// a return refunding that portion as points; never counts as earned.
	RestoreReturnPoints(ctx context.Context, tenantID, customerID, saleID, returnID string, points float64) (float64, error)
	GetBalance(ctx context.Context, tenantID, customerID string) (*LoyaltyAccount, error)
}
