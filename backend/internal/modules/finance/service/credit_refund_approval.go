package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// applyRefundChainOutcome completes (approved) or cancels (rejected) a pending
// credit refund on side rs whose approval chain closed (customer_refund for a
// customer's refund, supplier_payment for a supplier's). On approval it
// re-checks open credits under the party lock, consumes them, posts the refund
// journal and refreshes the party's balance; if the credit was spent
// meanwhile, the approval is refused.
func (s *DefaultService) applyRefundChainOutcome(ctx context.Context, paymentID, decision string, rs refundSide) error {
	var journalID, partyID string
	err := s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		resolved, err := tenant.ResolveScope(txCtx, "", "")
		if err != nil {
			return err
		}
		tenantID, companyID := resolved.TenantID, resolved.CompanyID
		locked, err := s.lockPaymentRow(txCtx, tenantID, companyID, paymentID)
		if err != nil {
			return err
		}
		if locked == nil {
			return apperr.NotFound("Payment", paymentID)
		}
		if st := lowerStatus(locked["status"]); st != "pending" {
			return apperr.Conflict("the payment is " + st + ", not waiting for approval")
		}
		if conv.ToBool(locked["voided"]) || locked["voided_at"] != nil {
			return apperr.Conflict("the payment is voided, not waiting for approval")
		}
		if lowerStatus(locked["payment_type"]) != rs.paymentType {
			return apperr.Conflict("the payment is not a " + rs.noun + " refund")
		}
		switch decision {
		case approvalchain.StatusRejected:
			cancelled, err := s.payments.Repo().Update(txCtx, "Payment", paymentID, map[string]any{
				"status": "cancelled", "updated_at": time.Now(),
			})
			if err != nil {
				return err
			}
			return crud.PublishStatusChange(txCtx, "Payment", paymentID, locked, cancelled)
		case approvalchain.StatusApproved:
		default:
			return apperr.Validation("unknown approval decision " + decision)
		}

		raw := decodeRefundRawPayload(locked["raw_payload"])
		base, err := s.companyBaseCurrency(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		currency := documentCurrency(locked, base)
		amount := money.Round(conv.ToFloat64(locked["amount"]), money.Decimals(currency))
		if !(amount > 0) || math.IsInf(amount, 0) {
			return apperr.Validation("amount must be positive")
		}
		partyID = strings.TrimSpace(crud.Stringify(locked[rs.partyField]))
		if partyID == "" {
			return apperr.Validation(rs.partyField + " is required on a " + rs.noun + " refund")
		}
		accountRef := strings.TrimSpace(crud.Stringify(locked["bank_account"]))
		if accountRef == "" {
			accountRef = strings.TrimSpace(crud.Stringify(raw["payment_account_id"]))
		}
		in := refundInput{
			rs: rs, partyID: partyID, amount: amount, currency: currency, account: accountRef,
			reference: strings.TrimSpace(crud.Stringify(locked["reference_number"])),
			notes:     strings.TrimSpace(crud.Stringify(raw["notes"])),
			sourceIDs: refundSourceIDs(raw["source_ids"]),
			key:       strings.TrimSpace(crud.Stringify(raw["idempotency_key"])),
			waited:    locked,
		}

		parties, _, err := s.Repo().ListForUpdate(txCtx, rs.partyEntity, map[string]any{
			"id": in.partyID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock %s: %w", rs.noun, err)
		}
		if len(parties) == 0 {
			return apperr.NotFound(strings.ToUpper(rs.noun[:1])+rs.noun[1:], in.partyID)
		}
		partyName := rs.partyName(parties[0])
		if partyName == "" {
			partyName = strings.TrimSpace(crud.Stringify(locked[strings.TrimSuffix(rs.partyField, "_id")+"_name"]))
		}

		day := s.pendingRefundDay(txCtx, companyID, raw["refund_date"], locked["paid_at"])
		account, err := s.cashOrBankAccount(txCtx, tenantID, companyID, in.account, rs.accountKind())
		if err != nil {
			return err
		}
		all, err := s.refundSources(txCtx, tenantID, companyID, rs, in.partyID, base, true)
		if err != nil {
			return err
		}
		sources, err := pickRefundSources(all, in, rs, day)
		if err != nil {
			return err
		}
		available := availableIn(sources, in.currency)
		if available <= 0 {
			return apperr.Validation(fmt.Sprintf("This %s has no %s credit to refund.", rs.noun, in.currency))
		}
		if exceedsAmount(in.amount, available, in.currency) {
			d := money.Decimals(in.currency)
			return apperr.Validation(fmt.Sprintf("The refund of %s %.*f is more than the %s's %s %.*f credit. Refund %.*f or less.",
				in.currency, d, in.amount, rs.noun, in.currency, d, available, d, available))
		}
		number := strings.TrimSpace(crud.Stringify(locked["payment_number"]))
		fx, err := s.documentFXFor(txCtx, tenantID, companyID, in.currency, day, "Refund "+number)
		if err != nil {
			return err
		}
		accountID := crud.Stringify(account["id"])
		subtype := strings.ToLower(strings.TrimSpace(crud.Stringify(account["account_subtype"])))
		method := strings.TrimSpace(crud.Stringify(locked["payment_method"]))
		if method == "" {
			if method, err = s.refundMethod(txCtx, tenantID, companyID, account); err != nil {
				return err
			}
		}
		if _, err := s.payments.Repo().Update(txCtx, "Payment", paymentID, map[string]any{
			"status": "completed", "exchange_rate": fx.Rate, "updated_at": time.Now(),
		}); err != nil {
			return fmt.Errorf("complete %s refund: %w", rs.noun, err)
		}
		actor := strings.TrimSpace(tenant.FromContext(txCtx).UserID)
		if actor == "" {
			actor = strings.TrimSpace(crud.Stringify(locked["created_by_id"]))
		}
		out, err := s.settleAndPostRefund(txCtx, tenantID, companyID, base, paymentID, number, partyName, in, fx, accountID, subtype, method, day, sources, available, actor)
		if err != nil {
			return err
		}
		journalID = out.JournalID
		return nil
	})
	if err != nil {
		return err
	}
	if decision == approvalchain.StatusApproved {
		logging.LogAuditTrail(ctx, "finance.credit_refund.recorded", "Payment", paymentID, "refund_credit",
			slog.String("side", rs.side), slog.String("party_id", partyID), slog.String("journal_id", journalID))
	}
	return nil
}

func (s *DefaultService) pendingRefundDay(ctx context.Context, companyID string, rawDate, paidAt any) time.Time {
	if text := strings.TrimSpace(crud.Stringify(rawDate)); text != "" {
		if d, err := time.Parse(time.DateOnly, text); err == nil {
			return d
		}
	}
	if t := parseJournalDate(paidAt); !t.IsZero() {
		return s.accountingDay(ctx, companyID, t, true)
	}
	return localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
}

func decodeRefundRawPayload(value any) map[string]any {
	switch v := value.(type) {
	case map[string]any:
		return v
	case json.RawMessage:
		var out map[string]any
		if json.Unmarshal(v, &out) == nil {
			return out
		}
	case []byte:
		var out map[string]any
		if json.Unmarshal(v, &out) == nil {
			return out
		}
	case string:
		var out map[string]any
		if json.Unmarshal([]byte(v), &out) == nil {
			return out
		}
	}
	return map[string]any{}
}

func refundSourceIDs(value any) []string {
	var out []string
	switch v := value.(type) {
	case []string:
		for _, id := range v {
			if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	case []any:
		for _, item := range v {
			if id := strings.TrimSpace(crud.Stringify(item)); id != "" && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}
