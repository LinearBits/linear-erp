package types

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// Base holds the common tenant-scoped fields for every giftcards entity.
// It has the same columns as store.BaseModel.
type Base struct {
	ID            string     `json:"id"                       db:"id"`
	TenantID      string     `json:"tenant_id,omitempty"      db:"tenant_id"`
	CompanyID     string     `json:"company_id,omitempty"     db:"company_id"`
	CreatedAt     time.Time  `json:"created_at"               db:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"               db:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at,omitempty"     db:"deleted_at"`
	CreatedByID   string     `json:"created_by_id,omitempty"  db:"created_by_id"`
	CreatedBy     string     `json:"created_by,omitempty"     db:"created_by"`
	IsSample      bool       `json:"is_sample,omitempty"      db:"is_sample"`
	Version       int64      `json:"version,omitempty"        db:"version"`
	Archived      bool       `json:"archived"                 db:"archived"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"    db:"archived_at"`
	ArchivedByID  string     `json:"archived_by_id,omitempty" db:"archived_by_id"`
	ArchiveReason string     `json:"archive_reason,omitempty" db:"archive_reason"`
}

type GiftCard struct {
	Base
	Code           string     `json:"card_number" db:"card_number"`
	InitialBalance float64    `json:"initial_balance" db:"initial_balance"`
	CurrentBalance float64    `json:"balance" db:"balance"`
	Currency       string     `json:"currency" db:"currency"`
	Status         string     `json:"status" db:"status"` // ACTIVE, EXHAUSTED, CANCELLED, EXPIRED
	ExpiresAt      *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	CustomerID     string     `json:"customer_id,omitempty" db:"customer_id"`
	PinHash        string     `json:"-" db:"pin_hash"`
	IssuedAt       *time.Time `json:"issued_at,omitempty" db:"issued_at"`
	IssuedBy       string     `json:"issued_by,omitempty" db:"issued_by"`
}

// IssueRequest issues a new card, or loads an existing one when CardNumber is
// set, for an external reference (e.g. a sale line). The reference is the
// idempotency key: a replay returns the card it already funded. Cards are in
// the company base currency; Currency, when set, must be it.
type IssueRequest struct {
	Amount        float64
	Currency      string
	CardNumber    string
	CustomerID    string
	ReferenceType string
	ReferenceID   string
	IssuedBy      string
}

type IssueResult struct {
	Card *GiftCard
	// PIN is the plaintext PIN, set only when a new card was issued now.
	PIN        string
	Reloaded   bool
	Idempotent bool
	// PINWithheld is set on a replay of a new-card issue: the PIN was shown
	// once, on the first response, and cannot be shown again.
	PINWithheld bool
	// PaymentID / JournalEntryID record how a manual issue was funded.
	PaymentID      string
	JournalEntryID string
}

// Funding modes for value added outside a sale (admin issue / top-up).
const (
	FundingPayment  = "payment"
	FundingGoodwill = "goodwill"
)

// Funding says where value added to a card came from: money taken
// (PaymentMethod cash|card|bank) or a manager's goodwill grant (Reason).
// SessionID (required for cash, refused otherwise) is the open POS session
// whose drawer takes the cash; it is recorded as a pay-in on that register.
type Funding struct {
	Mode             string
	PaymentMethod    string
	PaymentReference string
	Reason           string
	SessionID        string
}

// LoadRequest tops up the card Code. The reference is the idempotency key.
type LoadRequest struct {
	Code          string
	Amount        float64
	ReferenceType string
	ReferenceID   string
	Funding       Funding
}

type LoadResult struct {
	Card           *GiftCard
	PaymentID      string
	JournalEntryID string
	Idempotent     bool
}

// ManualIssueRequest issues a funded card outside a sale (POST /giftcards/issue)
// in the company base currency. IdempotencyKey (required) makes a retry
// return the card it already issued.
type ManualIssueRequest struct {
	CustomerID     string
	Amount         float64
	IdempotencyKey string
	Funding        Funding
}

// VerifyResult is a card whose PIN was just checked, with the redemption
// token checkout needs to charge it.
type VerifyResult struct {
	Card            *GiftCard
	RedemptionToken string
}

// ResetPINRequest replaces a card's PIN. A caller who is not a manager passes
// a manager's approval token (action reset_gift_card_pin, resource = card id).
type ResetPINRequest struct {
	CardID        string
	ApprovalToken string
}

// ReplaceCardRequest names the card to replace and why (lost, stolen…).
type ReplaceCardRequest struct {
	CardID string
	Reason string
}

// ReplaceCardResult is the cancelled card and its replacement with its
// one-time PIN.
type ReplaceCardResult struct {
	Replaced *GiftCard
	Card     *GiftCard
	PIN      string
}

type ResetPINResult struct {
	Card       *GiftCard
	PIN        string
	ApprovedBy string
}

// PinState is a card's PIN hash with its failed-attempt counters.
type PinState struct {
	Hash           string
	FailedAttempts int
	FirstFailedAt  *time.Time
	LockedUntil    *time.Time
}

type GiftCardLedger struct {
	Base
	GiftCardID         string  `json:"gift_card_id" db:"gift_card_id"`
	TransactionType    string  `json:"transaction_type" db:"transaction_type"` // ISSUE, REDEEM, REFUND, VOID, LOAD, BREAKAGE, BREAKAGE_REVERSAL
	Amount             float64 `json:"amount" db:"amount"`                     // Positive for issue/refund/load/breakage reversal, negative for redeem/void/breakage
	BalanceAfter       float64 `json:"balance_after" db:"balance_after"`
	ReferenceType      string  `json:"reference_type" db:"reference_type"` // e.g., SALE, RETURN, TOPUP
	ReferenceID        string  `json:"reference_id" db:"reference_id"`
	Notes              string  `json:"notes" db:"notes"`
	FundingRequestHash string  `json:"-" db:"-"`
}

type Repository interface {
	// GetByCode looks up a card by its business code, unique per company
	// (idx_gift_cards_code_company_unique).
	GetByCode(ctx context.Context, tenantID, companyID, code string) (*GiftCard, error)
	Create(ctx context.Context, card *GiftCard) error
	// MarkExpired flips an expired card's status without touching its balance,
	// and reports whether it did. A card counts as expired when
	// expiry_date <= expiryCutoff (normally now; earlier when the
	// company-timezone whole-day rule keeps a date-only expiry valid).
	MarkExpired(ctx context.Context, tenantID, cardID string, expiryCutoff time.Time) (bool, error)
	AddLedgerEntry(ctx context.Context, entry *GiftCardLedger) error
	// FindLedgerByReference returns an existing ledger entry for the given
	// (tenant, card, transaction type, reference) tuple, or nil if none exists.
	// It is the idempotency lookup that lets ChargeCard/LoadCard short-circuit a retried
	// charge/top-up for the same logical transaction instead of double-applying.
	FindLedgerByReference(ctx context.Context, tenantID, giftCardID, transactionType, referenceType, referenceID string) (*GiftCardLedger, error)
	// ChargeAtomic deducts amount from an ACTIVE, unexpired card in a single
	// conditional UPDATE, eliminating the read-modify-write double-spend race.
	GetByID(ctx context.Context, tenantID, cardID string) (*GiftCard, error)
	// Returns the post-charge balance and status. Returns ErrChargeNotApplied
	// if the card is missing, inactive, expired, or has insufficient balance.
	// A card counts as unexpired while expiry_date > expiryCutoff (normally now;
	// earlier when the company-timezone whole-day rule keeps a date-only expiry valid).
	ChargeAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (newBalance float64, newStatus string, err error)
	// LoadAtomic credits amount onto an ACTIVE or EXHAUSTED, unexpired card in a
	// single conditional UPDATE and returns the post-load balance and status.
	LoadAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (newBalance float64, newStatus string, err error)
	// ListRedemptionsForReference returns the company's REDEEM ledger rows whose
	// reference is (referenceType, referenceID) or (referenceType, "referenceID:<card>").
	ListRedemptionsForReference(ctx context.Context, tenantID, referenceType, referenceID string) ([]GiftCardLedger, error)
	// RefundAtomic credits amount back onto a card. An EXHAUSTED card becomes
	// ACTIVE again; EXPIRED or CANCELLED cards keep their status. A card
	// counts as unexpired while expiry_date > expiryCutoff.
	RefundAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (newBalance float64, newStatus string, err error)
	// LockByID reads the company's card FOR UPDATE (nil when missing).
	LockByID(ctx context.Context, tenantID, cardID string) (*GiftCard, error)
	// LockKey takes a transaction-scoped advisory lock on key.
	LockKey(ctx context.Context, key string) error
	// ListFundingForReference returns the company's ISSUE and LOAD rows for the
	// reference; with children it also matches "referenceID:<suffix>".
	ListFundingForReference(ctx context.Context, tenantID, referenceType, referenceID string, children bool) ([]GiftCardLedger, error)
	// VoidFundingAtomic takes amount back off a card whose balance still covers
	// it; cancel marks the card CANCELLED. ErrVoidNotApplied otherwise.
	VoidFundingAtomic(ctx context.Context, tenantID, cardID string, amount float64, cancel bool) (newBalance float64, newStatus string, err error)
	// SetPinHash stores the card's PIN hash (replacing any previous one) and
	// clears its failed-attempt counters and lockout.
	SetPinHash(ctx context.Context, tenantID, cardID, pinHash string) error
	// LockPinState reads the card's PIN row FOR UPDATE (nil when the card has
	// no PIN), so concurrent checks of one card count attempts one at a time.
	LockPinState(ctx context.Context, tenantID, cardID string) (*PinState, error)
	// SavePinAttempts stores the failed-attempt counters of a locked PIN row.
	SavePinAttempts(ctx context.Context, tenantID, cardID string, state PinState) error
	// CompanyDefaults returns the company's base currency (companies.currency)
	// and timezone; NotFound when the company does not exist.
	CompanyDefaults(ctx context.Context, tenantID, companyID string) (currency string, loc *time.Location, err error)
	// HeldBalances sums the company's live ACTIVE and EXPIRED cards in currency
	// that still hold value, by status and expiry, for OutstandingSummary.
	HeldBalances(ctx context.Context, tenantID, companyID, currency string) ([]HeldBalance, error)
	// BreakageCandidates lists the company's live cards that hold value and
	// are EXPIRED, or ACTIVE with an expiry at or before cutoff, by id after
	// afterID. The caller decides each by the whole-day rule under its lock.
	BreakageCandidates(ctx context.Context, tenantID, companyID string, cutoff time.Time, afterID string, limit int) ([]GiftCard, error)
	LockBreakageCandidates(ctx context.Context, tenantID, companyID string, cutoff time.Time) ([]GiftCard, error)
	// ExpireForBreakage empties a locked card that still holds value and marks
	// it EXPIRED; ErrBreakageNotApplied when it no longer holds value.
	ExpireForBreakage(ctx context.Context, tenantID, cardID string) error
	// OpenBreakage is the card's latest BREAKAGE entry that no
	// BREAKAGE_REVERSAL points at, or nil.
	OpenBreakage(ctx context.Context, tenantID, cardID string) (*GiftCardLedger, error)
	// RecognizedBreakage is what breakage took to income from the company's
	// cards in currency and has not been reversed, and on how many cards.
	RecognizedBreakage(ctx context.Context, tenantID, companyID, currency string) (amount float64, cards int64, err error)
}

// Ledger entries a card's expiry writes.
const (
	// LedgerBreakage takes the value left on an expired card off it: the
	// unused balance is recognised as gift card breakage income.
	LedgerBreakage = "BREAKAGE"
	// LedgerBreakageReversal puts that value back when the card's expiry is
	// extended, taking it back out of income.
	LedgerBreakageReversal = "BREAKAGE_REVERSAL"
)

type BreakageReview struct {
	Currency string  `json:"currency"`
	Cards    int     `json:"cards"`
	Amount   float64 `json:"amount"`
}

// BreakageResult is what one breakage run recognised as income: the value
// left on cards whose expiry has passed, and the cards it could not take.
type BreakageResult struct {
	Currency string            `json:"currency"`
	Cards    int64             `json:"cards"`
	Amount   float64           `json:"amount"`
	Failed   []BreakageFailure `json:"failed"`
	AsOf     time.Time         `json:"as_of"`
}

// BreakageFailure is a card a breakage run left as it was, and why.
type BreakageFailure struct {
	CardID     string `json:"card_id"`
	CardNumber string `json:"card_number"`
	Reason     string `json:"reason"`
}

// BreakageRunner is the daily run's entry point: it recognises the scoped
// company's expired balances when the company turned automatic breakage on
// (ran reports whether it did).
type BreakageRunner interface {
	AutoRecognizeBreakage(ctx context.Context) (result *BreakageResult, ran bool, err error)
}

// HeldBalance is the value held on the cards sharing a status and expiry.
type HeldBalance struct {
	Status    string
	ExpiresAt *time.Time
	Balance   float64
	Cards     int64
}

// OutstandingSummary is what the company still owes on its gift cards: the
// balance of every active card that has value left and has not expired (the
// whole-day rule in the company timezone, as at the till). Cancelled (voided),
// used up and expired cards owe nothing. Value left on expired cards is shown
// apart (ExpiredValue): the gift card liability account still carries it
// until breakage recognises it as income. RecognizedValue is what breakage
// has taken to income so far, net of reversals.
type OutstandingSummary struct {
	Currency     string  `json:"currency"`
	Outstanding  float64 `json:"outstanding"`
	Cards        int64   `json:"cards"`
	ExpiredValue float64 `json:"expired_value"`
	ExpiredCards int64   `json:"expired_cards"`
	// LapsedCards are the expired cards with value whose status still says
	// ACTIVE: the till refuses them, though a status filter lists them.
	LapsedCards     int64     `json:"lapsed_cards"`
	RecognizedValue float64   `json:"recognized_value"`
	RecognizedCards int64     `json:"recognized_cards"`
	AsOf            time.Time `json:"as_of"`

	CanRecognizeBreakage bool `json:"can_recognize_breakage"`
}

// ErrChargeNotApplied is returned by ChargeAtomic when the conditional deduction
// affected no row (insufficient balance, inactive, expired, or already depleted by
// a concurrent charge).
var ErrChargeNotApplied = errors.New("gift card charge not applied: insufficient balance or card not active")

// ErrLoadNotApplied is returned by LoadAtomic when the conditional credit affected
// no row (missing, cancelled, expired, or otherwise ineligible).
var ErrLoadNotApplied = errors.New("gift card load not applied: card not eligible")

// ErrVoidNotApplied is returned by VoidFundingAtomic when the card is missing or
// its balance no longer covers the amount being voided (it was spent).
var ErrVoidNotApplied = errors.New("gift card void not applied: card missing or balance already spent")

// ErrBreakageNotApplied is returned by ExpireForBreakage when the card is no
// longer in the state the change needs.
var ErrBreakageNotApplied = errors.New("gift card breakage not applied: card changed")

// ErrRefundNotApplied is returned by RefundAtomic when the card row is missing
// (deleted, archived or outside the company).
var ErrRefundNotApplied = errors.New("gift card refund not applied: card not found")

type Service interface {
	crud.Service
	Ledgers() crud.Service
	// IssueCard issues a funded card outside a sale: the funding is a payment
	// (Payment row + journal) or a manager goodwill grant (journal).
	IssueCard(ctx context.Context, tenantID string, req ManualIssueRequest) (*IssueResult, error)
	GetBalance(ctx context.Context, tenantID, code string) (*GiftCard, error)
	// ChargeCardByID redeems amount (whole cents) from the card for the
	// reference, spending the redemption token VerifyCard issued for it.
	// Idempotent per (card, reference).
	ChargeCardByID(ctx context.Context, tenantID, cardID, redemptionToken string, amount float64, referenceType, referenceID string) error
	// LoadCard tops a card up, funded by a payment or a manager goodwill grant,
	// in one transaction with its Payment row and journal. Idempotent per reference.
	LoadCard(ctx context.Context, tenantID string, req LoadRequest) (*LoadResult, error)
	// RefundCharges reverses every REDEEM recorded for the reference and returns
	// the total credited back. Already-refunded charges are skipped.
	RefundCharges(ctx context.Context, tenantID, referenceType, referenceID string) (float64, error)
	// IssueForReference issues (or, with CardNumber, loads) a card for an
	// external reference inside the caller's transaction. Idempotent per reference.
	IssueForReference(ctx context.Context, tenantID string, req IssueRequest) (*IssueResult, error)
	// VoidIssue reverses the ISSUE/LOAD rows of the reference (exact or
	// "referenceID:<suffix>") and returns the value taken back. Idempotent.
	VoidIssue(ctx context.Context, tenantID, referenceType, referenceID string) (float64, error)
	// VerifyCard looks a card up by code, checks its PIN and returns a
	// redemption token for the caller. Too many wrong PINs lock the card's
	// PIN checks for a while.
	VerifyCard(ctx context.Context, tenantID, code, pin string) (*VerifyResult, error)
	// ResetPIN gives the card a new PIN (manager, or a manager's approval
	// token), clears any lockout and returns the plaintext PIN once.
	ResetPIN(ctx context.Context, tenantID string, req ResetPINRequest) (*ResetPINResult, error)
	// ReplaceCard moves a lost or damaged card's balance to a new card and
	// cancels the old one. Managers only.
	ReplaceCard(ctx context.Context, tenantID string, req ReplaceCardRequest) (*ReplaceCardResult, error)
	// OutstandingSummary is what the caller's company still owes on its cards.
	OutstandingSummary(ctx context.Context, tenantID string) (*OutstandingSummary, error)
	RecognizeReviewedBreakage(ctx context.Context, tenantID string, review BreakageReview) (*BreakageResult, error)
	// RecognizeBreakage recognises the value left on the caller's company's
	// expired cards as income, card by card. Managers only.
	RecognizeBreakage(ctx context.Context, tenantID string) (*BreakageResult, error)
}
