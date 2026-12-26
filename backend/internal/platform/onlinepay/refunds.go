package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RefundOrder asks for money of a record's payment to go back to who paid.
type RefundOrder struct {
	Purpose     string
	ReferenceID string
	// Key names the refund: the same key asks for the same refund again, never
	// for a second one.
	Key string
	// Amount is in the payment's currency.
	Amount decimal.Decimal
}

// Refunded is a refund the provider took.
type Refunded struct {
	Amount   decimal.Decimal
	Currency string
	// ProviderPaymentID names the payment at the provider, ProviderRefundID the
	// refund: "" when the money had gone back another way already.
	ProviderPaymentID string
	ProviderRefundID  string
}

// RefundProblem is a refund that was not made. Staff says why in words for the
// company's staff; the payer is never shown it.
type RefundProblem struct {
	Staff string
	cause error
}

func (e *RefundProblem) Error() string { return "onlinepay: the refund was not made: " + e.Staff }
func (e *RefundProblem) Unwrap() error { return e.cause }

func refundProblem(staff string, cause error) error {
	return &RefundProblem{Staff: staff, cause: cause}
}

type refundRow struct {
	id, attemptID, status string
	minor                 int64
}

// maxPaidAttempts bounds the payments of one record a refund looks at.
const maxPaidAttempts = 5

// askedBack is what this server asked the provider to give back of an attempt,
// and what of it the provider is known to have given back; except is the key
// of a refund to leave out.
func (s *Service) askedBack(ctx context.Context, attemptID, except string) (asked, done int64, err error) {
	scope := tenant.FromContext(ctx)
	err = db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT COALESCE(sum(amount_minor), 0)::bigint,
			COALESCE(sum(amount_minor) FILTER (WHERE status = 'done'), 0)::bigint
		FROM online_payment_refunds WHERE tenant_id = $1 AND company_id = $2 AND attempt_id = $3 AND refund_key <> $4`,
		scope.TenantID, scope.CompanyID, attemptID, except).Scan(&asked, &done)
	if err != nil {
		return 0, 0, fmt.Errorf("onlinepay: read the refunds of a payment: %w", err)
	}
	return asked, done, nil
}

// Refund gives money of the record's payment back through the provider. It is
// kept before the provider is asked, so that the provider's message about it is
// not taken for a refund somebody made by hand, and asking again with the same
// key never gives the money back twice. Money that went back another way
// meanwhile counts: the provider is not asked for it again.
func (s *Service) Refund(ctx context.Context, o RefundOrder) (*Refunded, error) {
	if s == nil || s.pool == nil {
		return nil, refundProblem("Online payments are not set up on this server.", nil)
	}
	if db.TxFromContext(ctx) != nil {
		return nil, errInsideTx
	}
	if o.Key = strings.TrimSpace(o.Key); o.Key == "" || o.ReferenceID == "" || !o.Amount.IsPositive() {
		return nil, errors.New("onlinepay: a refund needs its record, a key and an amount")
	}
	account, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, refundProblem("The payment account is no longer connected. Give the money back in the provider's own pages.", nil)
	}
	provider, key, err := s.keys(ctx, account)
	if err != nil {
		return nil, refundProblem("The stored key of the payment account cannot be read. Give the money back in the provider's own pages.", err)
	}
	var (
		a     *Attempt
		row   refundRow
		minor int64
		back  bool
	)
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		back = false
		paid, err := s.attempts(ctx, `purpose = $3 AND reference_id = $4 AND provider_payment_id IS NOT NULL
			AND status IN ('paid', 'needs_review', 'refunded')`, maxPaidAttempts, o.Purpose, o.ReferenceID)
		if err != nil {
			return err
		}
		// A refund that was asked for before stays with its payment.
		bound, err := s.refundAttempt(ctx, o.Key)
		if err != nil {
			return err
		}
		problem := refundProblem("No online payment was found to give back.", nil)
		// A record is paid once. Should it be paid twice, the money goes back
		// from the first payment that still has it.
		for i := len(paid) - 1; i >= 0; i-- {
			switch {
			case bound != "" && paid[i].ID != bound:
				continue
			case paid[i].Provider != provider.Name():
				problem = refundProblem("This payment was taken with another payment account. Give the money back in the provider's own pages.", nil)
				continue
			}
			if a, err = s.byID(ctx, paid[i].ID, true); err != nil || a == nil {
				return cmpErr(err, "the payment is gone")
			}
			if minor, err = provider.Minor(o.Amount, a.Currency); err != nil {
				return refundProblem("This amount cannot be given back as it stands.", err)
			}
			_, done, err := s.askedBack(ctx, a.ID, o.Key)
			if err != nil {
				return err
			}
			// It went back already: with this refund, by hand at the provider,
			// or with an answer this server never got.
			back = a.RefundedMinor >= done+minor
			if left := a.AmountMinor - max(a.RefundedMinor, done); !back && minor > left {
				problem = refundProblem("Only "+s.money(max(left, 0), a.Currency, a.Provider)+" of this payment is left to give back.", nil)
				continue
			}
			if row, err = s.refundRow(ctx, a.ID, o.Key, minor); err != nil || !back {
				return err
			}
			return s.refundDone(ctx, a, row.id, "")
		}
		return problem
	})
	if err != nil {
		return nil, err
	}
	out := &Refunded{Amount: provider.Major(minor, a.Currency), Currency: a.Currency, ProviderPaymentID: a.ProviderPaymentID}
	if back {
		return out, nil
	}
	refund, err := provider.Refund(ctx, key, RefundRequest{Key: row.id, PaymentID: a.ProviderPaymentID, AmountMinor: minor})
	switch {
	case err == nil:
		out.ProviderRefundID = refund.ID
	case errors.Is(err, ErrAlreadyRefunded):
	default:
		return nil, s.refundFailed(ctx, provider, row.id, err)
	}
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		locked, err := s.byID(ctx, a.ID, true)
		if err != nil || locked == nil {
			return cmpErr(err, "the payment is gone")
		}
		return s.refundDone(ctx, locked, row.id, out.ProviderRefundID)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func cmpErr(err error, otherwise string) error {
	if err != nil {
		return err
	}
	return errors.New("onlinepay: " + otherwise)
}

// refundAttempt is the payment the refund a key names is asked of; "" for a
// key that is new.
func (s *Service) refundAttempt(ctx context.Context, key string) (string, error) {
	scope := tenant.FromContext(ctx)
	var attemptID string
	err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT attempt_id FROM online_payment_refunds
		WHERE tenant_id = $1 AND company_id = $2 AND refund_key = $3`, scope.TenantID, scope.CompanyID, key).Scan(&attemptID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("onlinepay: read a refund: %w", err)
	}
	return attemptID, nil
}

// refundRow finds the refund a key names, or starts it.
func (s *Service) refundRow(ctx context.Context, attemptID, key string, minor int64) (refundRow, error) {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, s.pool)
	var row refundRow
	err := q.QueryRow(ctx, `SELECT id, attempt_id, status, amount_minor FROM online_payment_refunds
		WHERE tenant_id = $1 AND company_id = $2 AND refund_key = $3 FOR UPDATE`, scope.TenantID, scope.CompanyID, key).
		Scan(&row.id, &row.attemptID, &row.status, &row.minor)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		row = refundRow{attemptID: attemptID, status: "asked", minor: minor}
		if err := q.QueryRow(ctx, `INSERT INTO online_payment_refunds (tenant_id, company_id, attempt_id, refund_key, amount_minor, tries)
			VALUES ($1, $2, $3, $4, $5, 1) RETURNING id`, scope.TenantID, scope.CompanyID, attemptID, key, minor).Scan(&row.id); err != nil {
			return row, fmt.Errorf("onlinepay: keep a refund: %w", err)
		}
		return row, nil
	case err != nil:
		return row, fmt.Errorf("onlinepay: read a refund: %w", err)
	case row.attemptID != attemptID || row.minor != minor:
		return row, apperr.Conflict("this refund was asked for before with another amount")
	}
	if row.status != "done" {
		if _, err := q.Exec(ctx, `UPDATE online_payment_refunds SET tries = tries + 1, updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, row.id); err != nil {
			return row, fmt.Errorf("onlinepay: count a refund's tries: %w", err)
		}
	}
	return row, nil
}

// refundDone notes that a refund went back, on the refund and on its locked
// attempt.
func (s *Service) refundDone(ctx context.Context, a *Attempt, refundID, providerRefundID string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_refunds SET status = 'done', problem = '',
			provider_refund_id = COALESCE(NULLIF($4, ''), provider_refund_id), updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, refundID, providerRefundID); err != nil {
		return fmt.Errorf("onlinepay: note a refund: %w", err)
	}
	_, done, err := s.askedBack(ctx, a.ID, "")
	if err != nil {
		return err
	}
	refunded := max(a.RefundedMinor, done)
	status := a.Status
	if a.Status == StatusPaid && refunded >= a.AmountMinor {
		status = StatusRefunded
	}
	_, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5`, `true`, status, refunded)
	return err
}

// refundFailed keeps why the provider did not make a refund and says it for the
// company's staff.
func (s *Service) refundFailed(ctx context.Context, provider Provider, refundID string, cause error) error {
	staff := provider.Title() + " could not be reached. Try again in a minute."
	var refused *ProviderError
	switch {
	case errors.As(cause, &refused):
		staff = provider.Title() + " refused the refund: " + refused.Message
	case errors.Is(cause, ErrBusy):
		staff = provider.Title() + " is still working on this refund. Try again in a minute."
	case errors.Is(cause, ErrKeyRefused), errors.Is(cause, ErrKeyPermission):
		staff = provider.Title() + " did not accept the stored key for a refund. Check the key in Settings, or give the money back in " + provider.Title() + "."
	}
	logging.LogInfraWarning(ctx, "onlinepay.refund_failed", "onlinepay.Service.Refund", "refund", cause)
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_refunds SET problem = $4, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, refundID, staff); err != nil {
		logging.LogInfraWarning(ctx, "onlinepay.refund_note_failed", "onlinepay.Service.Refund", "note", err)
	}
	return refundProblem(staff, cause)
}
