package onlinepay

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What a payment is for.
const (
	// PurposeInvoice is a payment of what is left to pay of a sales invoice.
	PurposeInvoice = "invoice"
	// PurposeOrder is a guest paying an online order before the shop makes it.
	PurposeOrder = "order"
)

// Where an attempt stands.
const (
	// StatusCreated can still be paid on the provider's page.
	StatusCreated = "created"
	// StatusProcessing was completed with a method that settles later.
	StatusProcessing = "processing"
	// StatusPaid is money taken and recorded for what it was paid for.
	StatusPaid = "paid"
	// StatusExpired and StatusFailed took no money.
	StatusExpired = "expired"
	StatusFailed  = "failed"
	// StatusRefunded was paid and given back in full at the provider.
	StatusRefunded = "refunded"
	// StatusNeedsReview is money taken that could not be recorded for what it
	// was paid for.
	StatusNeedsReview = "needs_review"
)

// Why a person has to look at an attempt.
const (
	// ReviewOverpaid: less was left to pay than arrived; the rest is a credit.
	ReviewOverpaid = "overpaid"
	// ReviewHeld: the record could not take the money, which is kept on the
	// customer's account.
	ReviewHeld = "held"
	// ReviewNotRecorded: the money is at the provider and nowhere in the books.
	ReviewNotRecorded = "not_recorded"
	// ReviewAmountMismatch: the provider took another amount than was asked.
	ReviewAmountMismatch = "amount_mismatch"
	// ReviewRefunded: money was given back at the provider; the books were not
	// changed.
	ReviewRefunded = "refunded"
	// ReviewRefundFailed: a refund accepted by the provider later failed or was canceled.
	ReviewRefundFailed = "refund_failed"
)

// Attempt is one try to pay a record online.
type Attempt struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Purpose     string `json:"purpose"`
	ReferenceID string `json:"reference_id"`
	// Amount is in the record's currency; AmountMinor as the provider counts.
	Amount      decimal.Decimal `json:"amount"`
	AmountMinor int64           `json:"-"`
	Currency    string          `json:"currency"`
	Status      string          `json:"status"`
	SessionID   string          `json:"-"`
	// ProviderPaymentID names the money at the provider.
	ProviderPaymentID string     `json:"provider_payment_id,omitempty"`
	CheckoutURL       string     `json:"-"`
	ReturnURL         string     `json:"-"`
	ExpiresAt         *time.Time `json:"-"`
	PaidAt            *time.Time `json:"paid_at,omitempty"`
	RefundedMinor     int64      `json:"-"`
	// Refunded is what was given back at the provider so far.
	Refunded    decimal.Decimal `json:"refunded"`
	FeeMinor    int64           `json:"-"`
	Fee         decimal.Decimal `json:"fee,omitempty"`
	FeeCurrency string          `json:"fee_currency,omitempty"`
	// PaymentID is the payment in the books, when there is one.
	PaymentID    string     `json:"payment_id,omitempty"`
	ReviewReason string     `json:"review_reason,omitempty"`
	ReviewNote   string     `json:"review_note,omitempty"`
	ReviewedAt   *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	// ProviderURL is the payment on the provider's own pages.
	ProviderURL string `json:"provider_url,omitempty"`
}

// Open reports an attempt that may still take money.
func (a *Attempt) Open() bool {
	return a != nil && (a.Status == StatusCreated || a.Status == StatusProcessing)
}

// settled reports money that was dealt with: nothing arrives for it again.
func (a *Attempt) settled() bool {
	return a.Status == StatusPaid || a.Status == StatusNeedsReview || a.Status == StatusRefunded
}

// NeedsReview reports an attempt a person has not looked at yet.
func (a *Attempt) NeedsReview() bool {
	return a != nil && a.ReviewReason != "" && a.ReviewedAt == nil
}

const attemptColumns = `id, provider, purpose, reference_id, amount::text, amount_minor, currency, status,
	COALESCE(provider_session_id, ''), COALESCE(provider_payment_id, ''), COALESCE(checkout_url, ''), return_url, expires_at, paid_at,
	refunded_minor, fee_minor, fee_currency, COALESCE(payment_id, ''), review_reason, review_note, reviewed_at, created_at, updated_at`

func (s *Service) scan(row pgx.Row) (*Attempt, error) {
	var a Attempt
	var amount string
	err := row.Scan(&a.ID, &a.Provider, &a.Purpose, &a.ReferenceID, &amount, &a.AmountMinor, &a.Currency, &a.Status,
		&a.SessionID, &a.ProviderPaymentID, &a.CheckoutURL, &a.ReturnURL, &a.ExpiresAt, &a.PaidAt,
		&a.RefundedMinor, &a.FeeMinor, &a.FeeCurrency, &a.PaymentID, &a.ReviewReason, &a.ReviewNote, &a.ReviewedAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // No attempt is an answer.
	}
	if err != nil {
		return nil, fmt.Errorf("onlinepay: read a payment attempt: %w", err)
	}
	if a.Amount, err = decimal.NewFromString(amount); err != nil {
		return nil, fmt.Errorf("onlinepay: read a payment attempt's amount: %w", err)
	}
	if p := s.providers[a.Provider]; p != nil {
		a.Refunded = p.Major(a.RefundedMinor, a.Currency)
		if a.FeeMinor > 0 {
			feeCurrency := a.FeeCurrency
			if feeCurrency == "" {
				feeCurrency = a.Currency
			}
			a.Fee = p.Major(a.FeeMinor, feeCurrency)
		}
	}
	return &a, nil
}

// one reads the first attempt of the scope's company that where selects; where
// begins after the company and its arguments are numbered from $3.
func (s *Service) one(ctx context.Context, where string, args ...any) (*Attempt, error) {
	scope := tenant.FromContext(ctx)
	return s.scan(db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT `+attemptColumns+` FROM online_payment_attempts
		WHERE tenant_id = $1 AND company_id = $2 AND `+where, append([]any{scope.TenantID, scope.CompanyID}, args...)...))
}

func (s *Service) attempts(ctx context.Context, where string, limit int, args ...any) ([]Attempt, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.pool).Query(ctx, `SELECT `+attemptColumns+` FROM online_payment_attempts
		WHERE tenant_id = $1 AND company_id = $2 AND `+where+fmt.Sprintf(` ORDER BY created_at DESC, id LIMIT %d`, limit),
		append([]any{scope.TenantID, scope.CompanyID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("onlinepay: list payment attempts: %w", err)
	}
	defer rows.Close()
	out := []Attempt{}
	for rows.Next() {
		a, err := s.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (s *Service) byID(ctx context.Context, id string, lock bool) (*Attempt, error) {
	where := `id = $3`
	if lock {
		where += ` FOR UPDATE`
	}
	return s.one(ctx, where, id)
}

func (s *Service) openFor(ctx context.Context, purpose, referenceID string) (*Attempt, error) {
	return s.one(ctx, `purpose = $3 AND reference_id = $4 AND status IN ('created', 'processing')`, purpose, referenceID)
}

// begin returns the record's open attempt, or starts a. The attempt is of
// account: one that was replaced or disconnected since it was read is refused,
// and from here on that waits until the attempt is closed. The account is
// locked last, after the attempt is in place: see [Service.replace].
func (s *Service) begin(ctx context.Context, account *stored, a Attempt) (*Attempt, error) {
	var out *Attempt
	err := db.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ db.Tx) error {
		var err error
		if out, err = s.openFor(ctx, a.Purpose, a.ReferenceID); err == nil && out == nil {
			out, err = s.insert(ctx, a)
		}
		if err != nil {
			return err
		}
		now, err := s.read(ctx, `FOR SHARE`)
		if err != nil {
			return err
		}
		if !now.is(account) {
			return errTryAgain
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// insert starts an attempt, or returns nil when the record already has an open
// one: another request was first.
func (s *Service) insert(ctx context.Context, a Attempt) (*Attempt, error) {
	scope := tenant.FromContext(ctx)
	return s.scan(db.Querier(ctx, s.pool).QueryRow(ctx, `INSERT INTO online_payment_attempts
			(tenant_id, company_id, provider, purpose, reference_id, amount, amount_minor, currency, return_url, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10)
		ON CONFLICT (tenant_id, company_id, purpose, reference_id) WHERE (status = ANY (ARRAY['created'::text, 'processing'::text])) DO NOTHING
		RETURNING `+attemptColumns,
		scope.TenantID, scope.CompanyID, a.Provider, a.Purpose, a.ReferenceID, a.Amount.String(), a.AmountMinor, a.Currency, a.ReturnURL, a.ExpiresAt))
}

// set changes an attempt that where still selects and returns it as it is
// afterwards, changed or not. assignments and where number their arguments
// from $4.
func (s *Service) set(ctx context.Context, id, assignments, where string, args ...any) (*Attempt, error) {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_attempts SET `+assignments+`, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND `+where,
		append([]any{scope.TenantID, scope.CompanyID, id}, args...)...); err != nil {
		return nil, fmt.Errorf("onlinepay: change a payment attempt: %w", err)
	}
	return s.byID(ctx, id, false)
}

// AttemptFilter selects attempts for the company's staff.
type AttemptFilter struct {
	Purpose     string
	ReferenceID string
	// NeedsReview keeps the ones nobody has looked at yet.
	NeedsReview bool
}

// Attempts lists the newest attempts of the scope's company.
func (s *Service) Attempts(ctx context.Context, f AttemptFilter) ([]Attempt, error) {
	if s == nil || s.pool == nil {
		return []Attempt{}, nil
	}
	where, args := `true`, []any{}
	if f.ReferenceID != "" {
		where, args = `purpose = $3 AND reference_id = $4`, []any{f.Purpose, f.ReferenceID}
	}
	if f.NeedsReview {
		where += ` AND review_reason <> '' AND reviewed_at IS NULL`
	}
	out, err := s.attempts(ctx, where, 100, args...)
	if err != nil {
		return nil, err
	}
	account, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if p := s.providers[out[i].Provider]; p != nil && account != nil && account.provider == out[i].Provider {
			out[i].ProviderURL = p.PaymentURL(out[i].ProviderPaymentID, account.live)
		}
	}
	return out, nil
}

// MarkReviewed records that somebody looked at an attempt and dealt with it.
func (s *Service) MarkReviewed(ctx context.Context, id string) (*Attempt, error) {
	if s == nil || s.pool == nil {
		return nil, apperr.NotFound("OnlinePayment", id)
	}
	before, err := s.byID(ctx, strings.TrimSpace(id), false)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, apperr.NotFound("OnlinePayment", id)
	}
	if !before.NeedsReview() {
		return before, nil
	}
	scope := tenant.FromContext(ctx)
	after, err := s.set(ctx, before.ID, `reviewed_at = $4, reviewed_by_id = NULLIF($5, '')`, `reviewed_at IS NULL`, s.now(ctx), scope.UserID)
	if err != nil {
		return nil, err
	}
	s.record(ctx, "OnlinePayment", before.ID, "online_payment_reviewed", map[string]any{
		"purpose": before.Purpose, "reference_id": before.ReferenceID, "review_reason": before.ReviewReason, "status": before.Status,
	})
	return after, nil
}

func newWebhookKey() string {
	raw := make([]byte, webhookKeyBytes)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}
