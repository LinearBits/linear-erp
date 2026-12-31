package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) hasPendingCheckout(ctx context.Context, provider string) (bool, error) {
	scope := tenant.FromContext(ctx)
	var pending bool
	if err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM online_payment_attempts
		 WHERE tenant_id = $1 AND company_id = $2 AND provider = $3
		   AND provider_payment_id IS NULL AND status IN ('created', 'processing')
		   AND created_at > now() - interval '1 day'
	)`, scope.TenantID, scope.CompanyID, provider).Scan(&pending); err != nil {
		return false, err
	}
	return pending, nil
}

// applyRefund notes money given back at the provider. The books are not
// changed: whether the invoice is open again, credited or written off is for
// a person to say. A refund made with Refund is not news.
func (s *Service) applyRefund(ctx context.Context, provider string, event *Event) error {
	if db.TxFromContext(ctx) != nil {
		return errInsideTx
	}
	var saved *Attempt
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		saved = nil
		// Resolve the target attempt BEFORE claiming the event id so an
		// out-of-order charge.refunded arriving before checkout.session.completed
		// is retried instead of permanently dropped.
		a, err := s.one(ctx, `provider = $3 AND provider_payment_id = $4 FOR UPDATE`, provider, event.PaymentID)
		if err != nil {
			return err
		}
		if a == nil {
			pending, qErr := s.hasPendingCheckout(ctx, provider)
			if qErr != nil {
				return qErr
			}
			if pending {
				return errors.New("onlinepay: refund arrived before its checkout payment id was recorded")
			}
			_, err = s.claim(ctx, provider, event)
			return err
		}
		if fresh, err := s.claim(ctx, provider, event); err != nil || !fresh {
			return err
		}
		if event.Currency != "" && !strings.EqualFold(event.Currency, a.Currency) {
			reason, note := ReviewAmountMismatch, s.title(provider)+" reported a refund in "+strings.ToUpper(event.Currency)+
				" for a payment taken in "+a.Currency+". Check the payment in "+s.title(provider)+"."
			saved, err = s.set(ctx, a.ID, `status = $4, review_reason = $5, review_note = $6, reviewed_at = NULL, reviewed_by_id = NULL`,
				`true`, StatusNeedsReview, reason, note)
			return err
		}
		if event.RefundedMinor <= a.RefundedMinor {
			return nil
		}
		status := a.Status
		if a.Status == StatusPaid && event.RefundedMinor >= a.AmountMinor {
			status = StatusRefunded
		}
		// Compare only against confirmed 'done' refunds so an unconfirmed
		// 'asked' row never hides a manual refund made at the provider.
		_, done, err := s.askedBack(ctx, a.ID, "")
		if err != nil {
			return err
		}
		if event.RefundedMinor <= done {
			_, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5`, `true`, status, event.RefundedMinor)
			return err
		}
		reason, note := ReviewRefunded, s.title(provider)+" gave back "+s.money(event.RefundedMinor, a.Currency, provider)+
			" of this payment. Your books were not changed: record the refund there."
		if a.NeedsReview() && a.ReviewReason != ReviewRefunded {
			reason, note = a.ReviewReason, a.ReviewNote+" "+note
		}
		saved, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5, review_reason = $6, review_note = $7,
			reviewed_at = NULL, reviewed_by_id = NULL`, `true`, status, event.RefundedMinor, reason, note)
		return err
	})
	if err != nil {
		return err
	}
	if saved != nil {
		s.tell(ctx, s.settler(saved.Purpose), saved)
	}
	return nil
}

// applyRefundFailed handles an asynchronous refund failure or cancellation
// reported by the provider after a refund was initially accepted as pending.
func (s *Service) applyRefundFailed(ctx context.Context, provider string, event *Event) error {
	if db.TxFromContext(ctx) != nil {
		return errInsideTx
	}
	var saved *Attempt
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		saved = nil
		a, err := s.one(ctx, `provider = $3 AND provider_payment_id = $4 FOR UPDATE`, provider, event.PaymentID)
		if err != nil {
			return err
		}
		if a == nil {
			pending, qErr := s.hasPendingCheckout(ctx, provider)
			if qErr != nil {
				return qErr
			}
			if pending {
				return errors.New("onlinepay: refund failure arrived before its checkout payment id was recorded")
			}
			_, err = s.claim(ctx, provider, event)
			return err
		}
		if fresh, err := s.claim(ctx, provider, event); err != nil || !fresh {
			return err
		}
		scope := tenant.FromContext(ctx)
		reasonText := event.FailureReason
		if reasonText == "" {
			reasonText = "refund failed at " + s.title(provider)
		}
		q := db.Querier(ctx, s.pool)
		var matchedMinor int64
		if event.RefundID != "" {
			rows, err := q.Query(ctx, `UPDATE online_payment_refunds
				SET status = 'failed', problem = $4, updated_at = now()
				WHERE tenant_id = $1 AND company_id = $2 AND attempt_id = $3 AND provider_refund_id = $5
				RETURNING amount_minor`,
				scope.TenantID, scope.CompanyID, a.ID, reasonText, event.RefundID)
			if err != nil {
				return fmt.Errorf("onlinepay: mark failed refund: %w", err)
			}
			amounts, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return fmt.Errorf("onlinepay: mark failed refund: %w", err)
			}
			for _, amt := range amounts {
				matchedMinor += amt
			}
			if len(amounts) == 0 {
				// Retry if an in-flight refund has not yet recorded its
				// provider_refund_id so returning an error rolls back s.claim.
				var inflight bool
				if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM online_payment_refunds
					WHERE tenant_id = $1 AND company_id = $2 AND attempt_id = $3
						AND status = 'asked' AND COALESCE(provider_refund_id, '') = '')`,
					scope.TenantID, scope.CompanyID, a.ID).Scan(&inflight); err != nil {
					return fmt.Errorf("onlinepay: check in-flight refund: %w", err)
				}
				if inflight {
					return errors.New("onlinepay: refund failure arrived before provider refund id was recorded")
				}
			}
		}
		_, done, err := s.askedBack(ctx, a.ID, "")
		if err != nil {
			return err
		}
		failedMinor := max(event.RefundedMinor, 0)
		if failedMinor == 0 {
			failedMinor = max(matchedMinor, 0)
		}
		note := s.title(provider) + " failed a refund of " + s.money(failedMinor, a.Currency, provider) +
			" (" + reasonText + "). Check the payment in " + s.title(provider) + " and reconcile your books."
		reviewReason := ReviewRefundFailed
		if a.NeedsReview() && a.ReviewReason != ReviewRefundFailed {
			reviewReason = a.ReviewReason
			note = a.ReviewNote + " " + note
		}
		// Subtract only the failed refund amount (never lower than confirmed
		// done refunds) so manual dashboard refunds are preserved.
		saved, err = s.set(ctx, a.ID, `status = $4, refunded_minor = GREATEST($5::bigint, GREATEST(0::bigint, refunded_minor - $6::bigint)),
			review_reason = $7, review_note = $8, reviewed_at = NULL, reviewed_by_id = NULL`,
			`true`, StatusNeedsReview, done, failedMinor, reviewReason, note)
		return err
	})
	if err != nil {
		return err
	}
	if saved != nil {
		s.tell(ctx, s.settler(saved.Purpose), saved)
	}
	return nil
}
