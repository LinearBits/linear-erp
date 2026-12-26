package onlinepay

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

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
			scope := tenant.FromContext(ctx)
			var pending bool
			if qErr := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM online_payment_attempts
				 WHERE tenant_id = $1 AND company_id = $2 AND provider = $3
				   AND provider_payment_id IS NULL AND status IN ('created', 'processing')
				   AND created_at > now() - interval '1 day'
			)`, scope.TenantID, scope.CompanyID, provider).Scan(&pending); qErr != nil {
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
		// What this server asked for itself is in the books by who asked.
		asked, _, err := s.askedBack(ctx, a.ID, "")
		if err != nil {
			return err
		}
		if event.RefundedMinor <= asked {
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
		if event.RefundID != "" {
			if _, err := q.Exec(ctx, `UPDATE online_payment_refunds
				SET status = 'failed', problem = $4, updated_at = now()
				WHERE tenant_id = $1 AND company_id = $2 AND attempt_id = $3 AND provider_refund_id = $5`,
				scope.TenantID, scope.CompanyID, a.ID, reasonText, event.RefundID); err != nil {
				return fmt.Errorf("onlinepay: mark failed refund: %w", err)
			}
		}
		_, done, err := s.askedBack(ctx, a.ID, "")
		if err != nil {
			return err
		}
		note := s.title(provider) + " failed a refund of " + s.money(event.RefundedMinor, a.Currency, provider) +
			" (" + reasonText + "). Check the payment in " + s.title(provider) + " and reconcile your books."
		reviewReason := ReviewRefundFailed
		if a.NeedsReview() && a.ReviewReason != ReviewRefundFailed {
			reviewReason = a.ReviewReason
			note = a.ReviewNote + " " + note
		}
		saved, err = s.set(ctx, a.ID, `status = $4, refunded_minor = $5, review_reason = $6, review_note = $7,
			reviewed_at = NULL, reviewed_by_id = NULL`, `true`, StatusNeedsReview, done, reviewReason, note)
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
