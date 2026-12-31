package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type reservedCardCredit struct {
	Kind   string  `json:"kind"`
	ID     string  `json:"id"`
	Amount float64 `json:"amount"`
}

type creditKey struct{ kind, id string }

type creditReservation struct {
	total         float64
	refundNumbers []string
}

func planCardRefundCredits(amount float64, currency string, sources []refundSource) []reservedCardCredit {
	decimals := money.Decimals(currency)
	left := amount
	var out []reservedCardCredit
	for _, src := range sources {
		if left <= 0 {
			break
		}
		take := money.Round(math.Min(left, src.open), decimals)
		if take <= 0 {
			continue
		}
		out = append(out, reservedCardCredit{Kind: src.kind, ID: src.id, Amount: take})
		left = money.Round(left-take, decimals)
	}
	return out
}

func decodeReservedCredits(raw any) []reservedCardCredit {
	switch v := raw.(type) {
	case []reservedCardCredit:
		return slices.Clone(v)
	case []any:
		out := make([]reservedCardCredit, 0, len(v))
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			kind := strings.TrimSpace(crud.Stringify(m["kind"]))
			id := strings.TrimSpace(crud.Stringify(m["id"]))
			amount := conv.ToFloat64(m["amount"])
			if kind != "" && id != "" && amount > 0 {
				out = append(out, reservedCardCredit{Kind: kind, ID: id, Amount: amount})
			}
		}
		return out
	default:
		return nil
	}
}

func (s *DefaultService) reservedCardCredits(ctx context.Context, tenantID, companyID, customerID, excludePaymentID string) (map[creditKey]creditReservation, error) {
	filter := map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"payment_type": types.PaymentTypeCustomerRefund, "status": "pending",
		"__skip_total": true, "__full_row": true,
	}
	if customerID != "" {
		filter["customer_id"] = customerID
	}
	out := map[creditKey]creditReservation{}
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.payments.Repo().List(ctx, "Payment", filter, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list pending card refunds: %w", err)
		}
		for _, row := range rows {
			id := crud.Stringify(row["id"])
			if (excludePaymentID != "" && id == excludePaymentID) ||
				conv.ToBool(row["voided"]) || row["voided_at"] != nil || !isCardRefund(row) {
				continue
			}
			raw := decodeRefundRawPayload(row["raw_payload"])
			reserved := decodeReservedCredits(raw["reserved_credits"])
			if len(reserved) == 0 {
				continue
			}
			num := strings.TrimSpace(crud.Stringify(row["payment_number"]))
			if num == "" {
				num = id
			}
			for _, item := range reserved {
				k := creditKey{kind: item.Kind, id: item.ID}
				cur := out[k]
				cur.total += item.Amount
				if !slices.Contains(cur.refundNumbers, num) {
					cur.refundNumbers = append(cur.refundNumbers, num)
				}
				out[k] = cur
			}
		}
		if int32(len(rows)) < pageSize {
			return out, nil
		}
	}
}

func (s *DefaultService) reservedCreditAmount(ctx context.Context, tenantID, companyID, customerID, sourceType, sourceID string) (float64, []string, error) {
	reserved, err := s.reservedCardCredits(ctx, tenantID, companyID, customerID, "")
	if err != nil {
		return 0, nil, err
	}
	entry := reserved[creditKey{kind: sourceType, id: sourceID}]
	return entry.total, entry.refundNumbers, nil
}

func (s *DefaultService) lockReservedCardSources(ctx context.Context, tenantID, companyID, base, paymentID string, reserved []reservedCardCredit) ([]refundSource, error) {
	out := make([]refundSource, 0, len(reserved))
	for _, item := range reserved {
		switch item.Kind {
		case types.AllocationCreditNote:
			note, err := s.lockInvoiceRow(ctx, tenantID, companyID, item.ID)
			if err != nil {
				return nil, err
			}
			if note == nil || !invoiceStatusAcceptsPayment(crud.Stringify(note["status"])) {
				return nil, apperr.Conflict("a credit note reserved for this card refund is no longer open")
			}
			open, err := invoiceSettlementAmount(note, "balance_due")
			if err != nil {
				return nil, err
			}
			used, err := invoiceSettlementAmount(note, "amount_paid")
			if err != nil {
				return nil, err
			}
			rate, err := documentRate(note, base)
			if err != nil {
				return nil, err
			}
			realOpen := roundAlloc(open, note)
			if item.Amount <= 0 {
				continue
			}
			if realOpen <= 0 || exceedsAlloc(item.Amount, realOpen, note) {
				return nil, apperr.Conflict(fmt.Sprintf("reserved credit note %s no longer covers %.*f (open: %.*f); manual review is required to complete card refund",
					crud.Stringify(note["invoice_number"]), allocDecimals(note), item.Amount, allocDecimals(note), realOpen))
			}
			out = append(out, refundSource{
				kind: types.AllocationCreditNote, id: item.ID, number: crud.Stringify(note["invoice_number"]),
				currency: documentCurrency(note, base), rate: rate, open: realOpen, limit: item.Amount, used: used, row: note,
			})
		case types.AllocationPayment:
			payment, err := s.lockPaymentRow(ctx, tenantID, companyID, item.ID)
			if err != nil {
				return nil, err
			}
			if payment == nil || !paymentStatusPostable(crud.Stringify(payment["status"])) || conv.ToBool(payment["voided"]) || payment["voided_at"] != nil {
				return nil, apperr.Conflict("a payment reserved for this card refund is no longer open")
			}
			open, err := s.paymentCreditOpen(ctx, tenantID, companyID, payment, base)
			if err != nil {
				return nil, err
			}
			rate, err := documentRate(payment, base)
			if err != nil {
				return nil, err
			}
			if item.Amount <= 0 {
				continue
			}
			if open <= 0 || exceedsAlloc(item.Amount, open, payment) {
				return nil, apperr.Conflict(fmt.Sprintf("reserved payment %s no longer covers %.*f (open: %.*f); manual review is required to complete card refund",
					crud.Stringify(payment["payment_number"]), allocDecimals(payment), item.Amount, allocDecimals(payment), open))
			}
			out = append(out, refundSource{
				kind: types.AllocationPayment, id: item.ID, number: crud.Stringify(payment["payment_number"]),
				currency: documentCurrency(payment, base), rate: rate, open: open, limit: item.Amount,
				used: roundAlloc(conv.ToFloat64(payment["amount"])-open, payment), row: payment,
			})
		default:
			return nil, apperr.Conflict(fmt.Sprintf("reserved credit source kind %q is unsupported; manual review is required to complete card refund", item.Kind))
		}
	}
	return out, nil
}

// completeCardRefund posts a refund the provider made, consumes its held
// credits, posts the refund journal, and refreshes the customer's balance in
// one transaction so subledger and general ledger move together.
func (s *DefaultService) completeCardRefund(ctx context.Context, refund *cardRefund) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	peek, err := s.payments.Repo().Get(ctx, "Payment", refund.paymentID)
	if err != nil {
		return err
	}
	if peek == nil || !rowInScope(peek, tenantID, companyID) {
		return apperr.NotFound("Payment", refund.paymentID)
	}
	return s.withJournalPostingTx(afterProvider(ctx), func(ctx context.Context, _ db.Tx) error {
		customerID := strings.TrimSpace(crud.Stringify(peek["customer_id"]))
		if customerID != "" {
			if _, _, err := s.Repo().ListForUpdate(ctx, customerRefundSide.partyEntity, map[string]any{
				"id": customerID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
			}, 1, 0); err != nil {
				return fmt.Errorf("lock customer: %w", err)
			}
		}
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
		relief := conv.ToFloat64(raw["credit_base_amount"])
		if reserved := decodeReservedCredits(raw["reserved_credits"]); len(reserved) > 0 {
			sources, err := s.lockReservedCardSources(ctx, tenantID, companyID, base, refund.paymentID, reserved)
			if err != nil {
				return err
			}
			actor := strings.TrimSpace(crud.Stringify(row["created_by_id"]))
			var consumedCredits []types.RefundedCredit
			if consumedCredits, relief, err = s.consumeRefundSources(ctx, tenantID, companyID, base, refund.paymentID, in, day, sources, actor); err != nil {
				return err
			}
			var consumedTotal float64
			for _, c := range consumedCredits {
				consumedTotal += c.Amount
			}
			decimals := money.Decimals(in.currency)
			if money.ToMinor(consumedTotal, decimals) < money.ToMinor(in.amount, decimals) {
				return apperr.Conflict(fmt.Sprintf("reserved credits only covered %.*f of the %.*f card refund; manual review is required to complete card refund",
					decimals, consumedTotal, decimals, in.amount))
			}
			delete(raw, "reserved_credits")
			raw["credit_base_amount"] = relief
		}
		delete(raw, "sending_since")
		raw["provider_refund_id"] = refund.providerRefundID
		if err := s.patchCardRefund(ctx, refund.paymentID, map[string]any{
			"status": "completed", "paid_at": day, "reference_number": refund.providerRefundID, "raw_payload": raw,
		}); err != nil {
			return err
		}
		if _, err := s.postRefundJournal(ctx, tenantID, companyID, refund.paymentID, refund.number, crud.Stringify(row["customer_name"]),
			in, fx, crud.Stringify(row["payment_account_id"]), "card_clearing", relief, day); err != nil {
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
		delete(raw, "reserved_credits")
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
