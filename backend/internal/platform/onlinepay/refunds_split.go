package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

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
		remaining = 0
		currency = ""
		paid, err := s.allPaidAttempts(ctx, o.Purpose, o.ReferenceID)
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
		if len(plan) == 0 || remaining > 0 {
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
