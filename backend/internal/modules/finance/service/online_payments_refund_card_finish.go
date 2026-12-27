package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// completeCardRefund posts a refund the provider made.
func (s *DefaultService) completeCardRefund(ctx context.Context, refund *cardRefund) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	return s.withJournalPostingTx(afterProvider(ctx), func(ctx context.Context, _ db.Tx) error {
		row, err := s.lockPaymentRow(ctx, tenantID, companyID, refund.paymentID)
		if err != nil {
			return err
		}
		if row == nil {
			return apperr.NotFound("Payment", refund.paymentID)
		}
		if status := lowerStatus(row["status"]); status == "completed" {
			return nil
		} else if status != "pending" {
			return apperr.Conflict("the refund is " + status)
		}
		base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
		if err != nil {
			return err
		}
		raw := maps.Clone(decodeRefundRawPayload(row["raw_payload"]))
		day := s.pendingRefundDay(ctx, companyID, raw["refund_date"], row["paid_at"])
		if day, err = s.openPostingDay(ctx, tenantID, companyID, day); err != nil {
			return err
		}
		in := refundInput{
			rs: customerRefundSide, partyID: crud.Stringify(row["customer_id"]), amount: conv.ToFloat64(row["amount"]),
			currency: refund.currency, reference: refund.providerRefundID, notes: crud.Stringify(raw["reason"]), waited: row,
		}
		fx := documentFX{Currency: refund.currency, Base: base, Rate: 1, RateDate: day, Foreign: refund.currency != base}
		if fx.Foreign {
			if fx.Rate, err = documentRate(row, base); err != nil {
				return err
			}
		}
		delete(raw, "sending_since")
		raw["provider_refund_id"] = refund.providerRefundID
		if err := s.patchCardRefund(ctx, refund.paymentID, map[string]any{
			"status": "completed", "paid_at": day, "reference_number": refund.providerRefundID, "raw_payload": raw,
		}); err != nil {
			return err
		}
		if _, err := s.postRefundJournal(ctx, tenantID, companyID, refund.paymentID, refund.number, crud.Stringify(row["customer_name"]),
			in, fx, crud.Stringify(row["payment_account_id"]), "card_clearing", conv.ToFloat64(raw["credit_base_amount"]), day); err != nil {
			return err
		}
		return s.finishRefund(ctx, tenantID, companyID, refund.paymentID, refund.number, "card", in)
	})
}

// cardRefundNotSent answers for a provider call that brought no refund. One
// that moved no money lets the credit go; otherwise the refund stays pending,
// since only asking again can tell.
func (s *DefaultService) cardRefundNotSent(ctx context.Context, refund *cardRefund, cause error) error {
	staff := "The payment provider did not answer. Try again in a minute."
	var problem *onlinepay.RefundProblem
	final := errors.As(cause, &problem) && problem.Final && !refund.resumed
	if problem != nil {
		staff = problem.Staff
	} else {
		logging.LogInfraWarning(ctx, "finance.card_refund.send_failed", "finance.service.refundOnlineInvoiceCard", "refund", cause)
	}
	if final {
		releaseCtx, cancel := context.WithTimeout(ctx, cardRefundRecordTimeout)
		defer cancel()
		if err := s.releaseCardRefund(releaseCtx, refund.paymentID, staff); err == nil {
			return apperr.Validation("The card refund was not made: " + staff)
		} else {
			logging.LogInfraWarning(ctx, "finance.card_refund.release_failed", "finance.service.refundOnlineInvoiceCard", "release", err)
		}
	}
	s.endCardRefundSend(ctx, refund)
	return apperr.Conflict(fmt.Sprintf("Card refund %s is not finished: %s Send the same refund again to finish it. If the provider shows no refund, cancel %s in Payments to stop it.",
		refund.number, staff, refund.number))
}

// cancelCardRefund opens the credit of a refund its staff stop again, in the
// transaction that saves the cancelled payment.
func (s *DefaultService) cancelCardRefund(ctx context.Context, row map[string]any) error {
	if err := s.stopCardRefund(ctx, row); err != nil {
		return err
	}
	tenantID, companyID := crud.Stringify(row["tenant_id"]), crud.Stringify(row["company_id"])
	if err := s.restoreRefundedCredit(ctx, tenantID, companyID, crud.Stringify(row["id"])); err != nil {
		return err
	}
	return s.refreshPartyBalances(ctx, tenantID, companyID, crud.Stringify(row["customer_id"]), "", false)
}

// releaseCardRefund closes a refund that was never made and opens its credit again.
func (s *DefaultService) releaseCardRefund(ctx context.Context, paymentID, why string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	return s.withJournalPostingTx(afterProvider(ctx), func(ctx context.Context, _ db.Tx) error {
		row, err := s.lockPaymentRow(ctx, tenantID, companyID, paymentID)
		if err != nil {
			return err
		}
		if row == nil || lowerStatus(row["status"]) != "pending" {
			return apperr.Conflict("the refund is not pending")
		}
		raw := maps.Clone(decodeRefundRawPayload(row["raw_payload"]))
		delete(raw, "sending_since")
		raw["problem"] = why
		if err := s.patchCardRefund(ctx, paymentID, map[string]any{"status": "failed", "raw_payload": raw}); err != nil {
			return err
		}
		if err := s.announceMove(ctx, "Payment", paymentID, row); err != nil {
			return err
		}
		if err := s.restoreRefundedCredit(ctx, tenantID, companyID, paymentID); err != nil {
			return err
		}
		return s.refreshPartyBalances(ctx, tenantID, companyID, crud.Stringify(row["customer_id"]), "", false)
	})
}

// endCardRefundSend lets the next try start at once. Left undone, the lease
// runs out by itself. It notes when the money went back, so finishing the books
// needs no provider.
func (s *DefaultService) endCardRefundSend(ctx context.Context, refund *cardRefund) {
	ctx, cancel := context.WithTimeout(ctx, cardRefundRecordTimeout)
	defer cancel()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err == nil {
		err = s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
			row, err := s.lockPaymentRow(ctx, resolved.TenantID, resolved.CompanyID, refund.paymentID)
			if err != nil || row == nil || lowerStatus(row["status"]) != "pending" {
				return err
			}
			raw := decodeRefundRawPayload(row["raw_payload"])
			delete(raw, "sending_since")
			if refund.sent {
				raw["money_sent"], raw["provider_refund_id"] = true, refund.providerRefundID
			}
			return s.patchCardRefund(ctx, refund.paymentID, map[string]any{"raw_payload": raw})
		})
	}
	if err != nil {
		logging.LogInfraWarning(ctx, "finance.card_refund.end_send_failed", "finance.service.refundOnlineInvoiceCard", "end_send", err)
	}
}

func (s *DefaultService) patchCardRefund(ctx context.Context, paymentID string, patch map[string]any) error {
	patch["updated_at"] = time.Now()
	if _, err := s.payments.Repo().Update(ctx, "Payment", paymentID, patch); err != nil {
		return fmt.Errorf("update card refund: %w", err)
	}
	return nil
}
