package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"net/http"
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
	// Final reports that neither this call nor an earlier one with the same key
	// moved money or will. Otherwise the
	// provider may still make the refund, or made part of it: only asking again
	// with the same key can tell.
	Final bool
	cause error
}

func (e *RefundProblem) Error() string { return "onlinepay: the refund was not made: " + e.Staff }
func (e *RefundProblem) Unwrap() error { return e.cause }

func refundProblem(staff string, cause error) error {
	return &RefundProblem{Staff: staff, Final: true, cause: cause}
}

type refundRow struct {
	id, attemptID, status, providerRefundID string
	minor                                   int64
	// unsure is a refund that was asked for before and got no answer: the
	// money may have gone back then.
	unsure bool
}

// maxPaidAttempts bounds the payments of one record a refund looks at.
const maxPaidAttempts = 5

// askedBack is what this server asked the provider to give back of an attempt
// (excluding definitively failed requests), and what of it the provider is
// known to have given back; except is the key of a refund to leave out.
func (s *Service) askedBack(ctx context.Context, attemptID, except string) (asked, done int64, err error) {
	scope := tenant.FromContext(ctx)
	err = db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT COALESCE(sum(amount_minor) FILTER (WHERE status IN ('asked', 'done')), 0)::bigint,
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
	out, err := s.refund(ctx, o)
	var problem *RefundProblem
	if errors.As(err, &problem) && problem.Final && s != nil && s.pool != nil {
		// An earlier try, or another part of this refund, may have moved money.
		moved, qErr := s.refundMayBeMade(ctx, o.Key)
		if qErr != nil {
			logging.LogInfraWarning(ctx, "onlinepay.refund_check_failed", "onlinepay.Service.Refund", "check", qErr)
		}
		problem.Final = qErr == nil && !moved
	}
	return out, err
}

func (s *Service) refundMayBeMade(ctx context.Context, key string) (bool, error) {
	scope := tenant.FromContext(ctx)
	var moved bool
	err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM online_payment_refunds
		WHERE tenant_id = $1 AND company_id = $2 AND (refund_key = $3 OR starts_with(refund_key, $3 || ':')) AND status IN ('asked', 'done'))`,
		scope.TenantID, scope.CompanyID, strings.TrimSpace(key)).Scan(&moved)
	return moved, err
}

func (s *Service) refund(ctx context.Context, o RefundOrder) (*Refunded, error) {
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
		a          *Attempt
		row        refundRow
		minor      int64
		back       bool
		isRetry    bool
		paidCount  int
		splitTotal int64
	)
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		back = false
		isRetry = false
		splitTotal = 0
		paid, err := s.attempts(ctx, `purpose = $3 AND reference_id = $4 AND provider_payment_id IS NOT NULL
			AND status IN ('paid', 'needs_review', 'refunded')`, maxPaidAttempts, o.Purpose, o.ReferenceID)
		if err != nil {
			return err
		}
		paidCount = len(paid)
		// A refund that was asked for before stays with its payment.
		bound, err := s.refundAttempt(ctx, o.Key)
		if err != nil {
			return err
		}
		if bound == "" {
			if slices, err := s.refundSlices(ctx, o.Key, paid); err != nil {
				return err
			} else if len(slices) > 0 {
				return errSplitRefund
			}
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
			asked, done, err := s.askedBack(ctx, a.ID, o.Key)
			if err != nil {
				return err
			}
			// Reserve against both completed and in-flight ('asked') refunds so
			// concurrent callers with distinct keys cannot over-refund.
			reserved := max(a.RefundedMinor, asked)
			left := a.AmountMinor - reserved
			// Match a refund already made at the provider only if no other
			// outstanding request could account for the same money.
			back = asked == done && a.RefundedMinor >= done+minor
			if !back && minor > left {
				splitTotal += max(left, 0)
				problem = refundProblem("Only "+s.money(max(left, 0), a.Currency, a.Provider)+" of this payment is left to give back.", nil)
				continue
			}
			if row, err = s.refundRow(ctx, a.ID, o.Key, minor); err != nil {
				return err
			}
			isRetry = row.status == "done"
			if !back && !isRetry {
				return nil
			}
			back = true
			return s.refundDone(ctx, a, row.id, "")
		}
		if bound == "" && paidCount > 1 && splitTotal > 0 {
			return errSplitRefund
		}
		return problem
	})
	if errors.Is(err, errSplitRefund) {
		return s.refundAcrossAttempts(ctx, provider, o)
	}
	if err != nil {
		return nil, err
	}
	out := &Refunded{Amount: provider.Major(minor, a.Currency), Currency: a.Currency, ProviderPaymentID: a.ProviderPaymentID}
	if back {
		out.ProviderRefundID = row.providerRefundID
		return out, nil
	}
	refund, err := provider.Refund(ctx, key, RefundRequest{Key: row.id, PaymentID: a.ProviderPaymentID, AmountMinor: minor, Currency: a.Currency})
	switch {
	case err == nil:
		out.ProviderRefundID = refund.ID
	case errors.Is(err, ErrAlreadyRefunded):
		// Never treat another concurrent key's refund as completing this key.
		// Only succeed if this exact row was already completed on an earlier call.
		var reconciled bool
		rErr := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
			scope := tenant.FromContext(ctx)
			var status string
			if qErr := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT status FROM online_payment_refunds
				WHERE tenant_id = $1 AND company_id = $2 AND id = $3 FOR UPDATE`,
				scope.TenantID, scope.CompanyID, row.id).Scan(&status); qErr != nil {
				return qErr
			}
			reconciled = status == "done"
			return nil
		})
		if rErr != nil {
			return nil, rErr
		}
		if !reconciled {
			return nil, s.refundFailed(ctx, provider, row, ErrAlreadyRefunded)
		}
		return out, nil
	default:
		return nil, s.refundFailed(ctx, provider, row, err)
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

// AbandonRefund lets go of a refund whose answer never came: its amount may be
// given back again, and should the provider have made it after all, its message
// asks for a person. It refuses a refund the provider made any part of. It
// runs in the caller's transaction.
func (s *Service) AbandonRefund(ctx context.Context, key string) error {
	if s == nil || s.pool == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, s.pool)
	var made bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM online_payment_refunds
		WHERE tenant_id = $1 AND company_id = $2 AND (refund_key = $3 OR starts_with(refund_key, $3 || ':')) AND status = 'done')`,
		scope.TenantID, scope.CompanyID, key).Scan(&made); err != nil {
		return fmt.Errorf("onlinepay: read a refund: %w", err)
	}
	if made {
		return apperr.Conflict("Money of this refund already went back to the customer's card. Finish the refund on its invoice.")
	}
	if _, err := q.Exec(ctx, `UPDATE online_payment_refunds SET status = 'failed', problem = 'Stopped by staff.', updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND (refund_key = $3 OR starts_with(refund_key, $3 || ':')) AND status = 'asked'`,
		scope.TenantID, scope.CompanyID, key); err != nil {
		return fmt.Errorf("onlinepay: let go of a refund: %w", err)
	}
	return nil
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
	err := q.QueryRow(ctx, `SELECT id, attempt_id, status, amount_minor, COALESCE(provider_refund_id, '') FROM online_payment_refunds
		WHERE tenant_id = $1 AND company_id = $2 AND refund_key = $3 FOR UPDATE`, scope.TenantID, scope.CompanyID, key).
		Scan(&row.id, &row.attemptID, &row.status, &row.minor, &row.providerRefundID)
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
	row.unsure = row.status == "asked"
	if row.status != "done" {
		if _, err := q.Exec(ctx, `UPDATE online_payment_refunds SET status = 'asked', tries = tries + 1, updated_at = now()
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
// company's staff. Terminal refusals mark the row 'failed' so askedBack() stops
// reserving its amount and future manual provider refunds still alert staff. An
// answer that says nothing about an earlier try nobody heard back from leaves
// the row 'asked'.
func (s *Service) refundFailed(ctx context.Context, provider Provider, row refundRow, cause error) error {
	staff := provider.Title() + " could not be reached. Try again in a minute."
	terminal := false
	var refused *ProviderError
	switch {
	case errors.As(cause, &refused) && (refused.Status >= http.StatusInternalServerError || refused.Status == http.StatusTooManyRequests):
		staff = provider.Title() + " could not take the refund right now. Try again in a minute."
	case errors.As(cause, &refused):
		staff = provider.Title() + " refused the refund: " + refused.Message
		terminal = true
	case errors.Is(cause, ErrAlreadyRefunded):
		staff = provider.Title() + " reports this payment was already refunded. Check the payment in " + provider.Title() + " before recording a refund."
		terminal = !row.unsure
	case errors.Is(cause, ErrBusy):
		staff = provider.Title() + " is still working on this refund. Try again in a minute."
	case errors.Is(cause, ErrKeyRefused), errors.Is(cause, ErrKeyPermission):
		staff = provider.Title() + " did not accept the stored key for a refund. Check the key in Settings, or give the money back in " + provider.Title() + "."
		terminal = !row.unsure
	}
	logging.LogInfraWarning(ctx, "onlinepay.refund_failed", "onlinepay.Service.Refund", "refund", cause)
	status := "asked"
	if terminal {
		status = "failed"
	}
	s.noteRefund(ctx, row.id, status, staff)
	return &RefundProblem{Staff: staff, Final: terminal, cause: cause}
}

func (s *Service) noteRefund(ctx context.Context, id, status, problem string) {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE online_payment_refunds SET status = $4, problem = $5, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id, status, problem); err != nil {
		logging.LogInfraWarning(ctx, "onlinepay.refund_note_failed", "onlinepay.Service.Refund", "note", err)
	}
}

// refundSlices are the refunds a key asked for when it was split over several
// payments, by payment.
func (s *Service) refundSlices(ctx context.Context, key string, paid []Attempt) (map[string]refundRow, error) {
	keys := make([]string, 0, len(paid))
	for i := range paid {
		keys = append(keys, sliceKey(key, paid[i].ID))
	}
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.pool).Query(ctx, `SELECT id, attempt_id, status, amount_minor, COALESCE(provider_refund_id, '')
		FROM online_payment_refunds WHERE tenant_id = $1 AND company_id = $2 AND refund_key = ANY($3::text[])`,
		scope.TenantID, scope.CompanyID, keys)
	if err != nil {
		return nil, fmt.Errorf("onlinepay: read a split refund: %w", err)
	}
	defer rows.Close()
	out := map[string]refundRow{}
	for rows.Next() {
		var row refundRow
		if err := rows.Scan(&row.id, &row.attemptID, &row.status, &row.minor, &row.providerRefundID); err != nil {
			return nil, fmt.Errorf("onlinepay: read a split refund: %w", err)
		}
		out[row.attemptID] = row
	}
	return out, rows.Err()
}

func sliceKey(key, attemptID string) string { return key + ":" + attemptID }

var errSplitRefund = errors.New("onlinepay: refund spans multiple paid attempts")

// refundAcrossAttempts splits a refund that exceeds any single paid attempt
// across multiple paid attempts (oldest first), using deterministic per-attempt
// sub-keys (<key>:<attempt_id>) so retries remain idempotent.
func (s *Service) refundAcrossAttempts(ctx context.Context, provider Provider, o RefundOrder) (*Refunded, error) {
	account, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, refundProblem("The payment account is no longer connected. Give the money back in the provider's own pages.", nil)
	}
	_, key, err := s.keys(ctx, account)
	if err != nil {
		return nil, refundProblem("The stored key of the payment account cannot be read. Give the money back in the provider's own pages.", err)
	}
	type slice struct {
		attemptID string
		paymentID string
		currency  string
		minor     int64
		row       refundRow
	}
	var plan []slice
	var remaining int64
	var currency string
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		plan = nil
		paid, err := s.attempts(ctx, `purpose = $3 AND reference_id = $4 AND provider_payment_id IS NOT NULL
			AND status IN ('paid', 'needs_review', 'refunded')`, maxPaidAttempts, o.Purpose, o.ReferenceID)
		if err != nil {
			return err
		}
		// A split that was asked for before keeps its parts.
		asked, err := s.refundSlices(ctx, o.Key, paid)
		if err != nil {
			return err
		}
		for i := len(paid) - 1; i >= 0; i-- {
			if paid[i].Provider != provider.Name() {
				continue
			}
			before, again := asked[paid[i].ID]
			if len(asked) > 0 && !again {
				continue
			}
			a, err := s.byID(ctx, paid[i].ID, true)
			if err != nil || a == nil {
				return cmpErr(err, "the payment is gone")
			}
			if currency == "" {
				currency = a.Currency
				if remaining, err = provider.Minor(o.Amount, currency); err != nil {
					return refundProblem("This amount cannot be given back as it stands.", err)
				}
			} else if !strings.EqualFold(currency, a.Currency) {
				continue
			}
			if remaining <= 0 {
				break
			}
			subKey := sliceKey(o.Key, a.ID)
			take := before.minor
			if !again {
				reserved, _, err := s.askedBack(ctx, a.ID, subKey)
				if err != nil {
					return err
				}
				left := a.AmountMinor - max(a.RefundedMinor, reserved)
				if left <= 0 {
					continue
				}
				take = min(remaining, left)
			}
			row, err := s.refundRow(ctx, a.ID, subKey, take)
			if err != nil {
				return err
			}
			plan = append(plan, slice{attemptID: a.ID, paymentID: a.ProviderPaymentID, currency: a.Currency, minor: take, row: row})
			remaining -= take
		}
		if remaining > 0 {
			return refundProblem("The remaining online payments do not cover this refund amount.", nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var lastID, lastPayment string
	var refundedTotal int64
	for i, sl := range plan {
		if sl.row.status == "done" {
			lastID, lastPayment = sl.row.providerRefundID, sl.paymentID
			refundedTotal += sl.minor
			continue
		}
		refund, rErr := provider.Refund(ctx, key, RefundRequest{Key: sl.row.id, PaymentID: sl.paymentID, AmountMinor: sl.minor, Currency: sl.currency})
		if rErr != nil {
			failed := s.refundFailed(ctx, provider, sl.row, rErr)
			var problem *RefundProblem
			if !errors.As(failed, &problem) {
				return nil, failed
			}
			if problem.Final {
				for _, later := range plan[i+1:] {
					if later.row.status != "done" && !later.row.unsure {
						s.noteRefund(ctx, later.row.id, "failed", problem.Staff)
					}
				}
			}
			if refundedTotal > 0 {
				problem.Staff = s.money(refundedTotal, currency, provider.Name()) + " of it went back. " + problem.Staff
			}
			return nil, failed
		}
		lastID, lastPayment = refund.ID, sl.paymentID
		refundedTotal += sl.minor
		if err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
			locked, err := s.byID(ctx, sl.attemptID, true)
			if err != nil || locked == nil {
				return cmpErr(err, "the payment is gone")
			}
			return s.refundDone(ctx, locked, sl.row.id, refund.ID)
		}); err != nil {
			return nil, err
		}
	}
	return &Refunded{Amount: provider.Major(refundedTotal, currency), Currency: currency, ProviderPaymentID: lastPayment, ProviderRefundID: lastID}, nil
}
