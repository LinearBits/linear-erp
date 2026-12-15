package plugincaps

import (
	"context"
	"time"
)

// GiftCardPort is the canonical gift-card debit/credit capability provided by
// the giftcards module. Sales and POS must use this instead of generic CRUD
// balance patches on gift_cards.balance.
type GiftCardPort interface {
	// ChargeByID redeems amount (whole cents) from the card, spending the
	// redemption token its PIN check issued, on the caller's transaction.
	// Idempotent per (card, reference).
	ChargeByID(ctx context.Context, tenantID, companyID, cardID, redemptionToken string, amount float64, referenceType, referenceID string) error
	// RefundCharges credits back every charge recorded against referenceID
	// (exact match or "referenceID:<card>") and returns the amount restored.
	// Idempotent: charges already refunded are skipped.
	RefundCharges(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error)
	// IssueCard issues a new card (or loads req.CardNumber) for a reference,
	// on the caller's transaction when ctx carries one. Idempotent on
	// (tenant, company, ReferenceType, ReferenceID): a replay adds no value.
	IssueCard(ctx context.Context, req GiftCardIssueRequest) (*GiftCardIssueResult, error)
	// VoidIssue reverses the ISSUE/LOAD rows recorded for referenceID (exact
	// or "referenceID:<suffix>") and returns the value taken back. It refuses
	// when a card's balance no longer covers what it was loaded with.
	// Idempotent: reversed rows are skipped.
	VoidIssue(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error)
}

// GiftCardIssueRequest asks the gift card owner to issue or top up a card.
type GiftCardIssueRequest struct {
	TenantID, CompanyID string
	Amount              float64 // > 0, value loaded onto the card
	Currency            string  // optional; company default when empty
	CardNumber          string  // optional: when set, LOAD (top up) this existing active card instead of issuing a new one
	CustomerID          string  // optional owner
	ReferenceType       string  // required, e.g. "sale"
	ReferenceID         string  // required, e.g. "<saleID>:<lineIndex>"; idempotency key together with ReferenceType
	IssuedBy            string  // acting user id
}

// GiftCardIssueResult is the card after IssueCard.
type GiftCardIssueResult struct {
	CardID     string
	CardNumber string
	PIN        string // plaintext, only on first issue of a new card; empty on reload/replay
	Balance    float64
	Currency   string
	ExpiresAt  *time.Time
	Reloaded   bool
	Idempotent bool // true when the reference was already applied (replay): no value added
	// PINWithheld is true on a replay of a new-card issue (not a reload): the
	// PIN was shown once, on the first response, and cannot be shown again.
	PINWithheld bool
}
