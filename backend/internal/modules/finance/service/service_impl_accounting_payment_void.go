package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// postedPaymentJournal is the cash journal of a payment. A receipt or
// disbursement is posted as "payment:<id>". A customer settlement is posted
// by sales as "customer-settlement:<id>".
func (s *DefaultService) postedPaymentJournal(ctx context.Context, tenantID, companyID, paymentID string) (*types.Journal, error) {
	for _, key := range []string{
		documentJournalKey("payment", paymentID),
		documentJournalKey("customer-settlement", paymentID),
		documentJournalKey("store-credit-deposit", paymentID),
	} {
		journal, err := s.postedJournalByDedupeKey(ctx, tenantID, companyID, key)
		if err != nil {
			return nil, fmt.Errorf("payment journal lookup: %w", err)
		}
		if journal != nil {
			return journal, nil
		}
	}
	return nil, nil
}

// reverseSettlementStatement writes the opposite of the customer-statement
// line a settlement recorded, so a voided settlement does not stay on the
// statement. The payment amount was stored negative; the reversal is positive.
func (s *DefaultService) reverseSettlementStatement(ctx context.Context, tenantID, companyID string, payment *types.Payment, reason string) error {
	if payment == nil || strings.TrimSpace(payment.CustomerID) == "" {
		return nil
	}
	rows, _, err := s.Repo().List(ctx, "CustomerTransaction", map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"reference_id": payment.ID, "transaction_type": "void_reversal", "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return fmt.Errorf("lookup settlement reversal: %w", err)
	}
	if len(rows) > 0 {
		return nil
	}
	now := time.Now().UTC()
	id := uuid.New().String()
	line, err := s.Repo().Create(ctx, "CustomerTransaction", map[string]any{
		"id": id, "tenant_id": tenantID, "company_id": companyID,
		"customer_id": payment.CustomerID, "transaction_type": "void_reversal",
		"reference_type": "payment", "reference_id": payment.ID,
		"payment_method": payment.PaymentMethod, "amount": payment.Amount,
		"notes": reason, "created_at": now, "updated_at": now,
	})
	if err != nil {
		return fmt.Errorf("reverse settlement statement: %w", err)
	}
	// It follows from the void of the payment, which the company's rules judge.
	return crud.PublishCreated(rulehooks.Settled(ctx), "CustomerTransaction", id, line)
}

// reversePaymentDrawer reverses a payment's register pay-in, or puts back the
// cash a deposit refund took out of the drawer. A drawer whose session is
// already closed is left as counted; the ledger reversal still stands.
func (s *DefaultService) reversePaymentDrawer(ctx context.Context, tenantID, companyID string, payment *types.Payment) error {
	if payment == nil {
		return nil
	}
	referenceType := any("customer_settlement")
	reason, notes, keyPrefix := "customer_settlement_void", "Void of customer account settlement", "settle-cash-void:"
	recordedAs, movement, reversal := "customer_settlement", "pay_in", "refund"
	switch lowerStatus(payment.PaymentType) {
	case "store_credit_deposit":
		// Older store-credit deposits recorded their pay-in as a customer settlement.
		referenceType = map[string]any{"$in": []any{"store_credit_deposit", "customer_settlement"}}
		reason, notes, keyPrefix = "store_credit_deposit_void", "Void of store credit deposit", "store-credit-cash-void:"
	case types.PaymentTypeCustomerDeposit:
		referenceType, recordedAs = payment.PaymentType, payment.PaymentType
		reason, notes, keyPrefix = "customer_deposit_void", "Void of deposit "+payment.PaymentNumber, "deposit-cash-void:"
	case types.PaymentTypeDepositRefund:
		referenceType, recordedAs, movement, reversal = payment.PaymentType, payment.PaymentType, "refund", "pay_in"
		reason, notes, keyPrefix = "deposit_refund_void", "Void of deposit refund "+payment.PaymentNumber, "deposit-cash-void:"
	}
	rows, _, err := s.Repo().List(ctx, "CashMovement", map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"reference_type": referenceType, "reference_id": payment.ID,
		"movement_type": movement, "__skip_total": true,
	}, 2, 0)
	if err != nil {
		return fmt.Errorf("lookup settlement drawer movement: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	if len(rows) > 1 {
		return apperr.Conflict("settlement has multiple drawer pay-ins; reconcile them before voiding the payment")
	}
	if s.drawerRefunds == nil {
		return apperr.ServiceUnavailable("POS drawer reversal is unavailable")
	}
	amount, ok := conv.AsFloat64(rows[0]["amount"])
	if !ok || amount <= 0 {
		return apperr.Conflict("settlement drawer pay-in has an invalid amount")
	}
	_, err = s.drawerRefunds.AdjustRegisterCash(ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID:     crud.Stringify(rows[0]["register_id"]),
		SessionID:      crud.Stringify(rows[0]["session_id"]),
		Type:           reversal,
		Amount:         amount,
		Reason:         reason,
		TenantID:       tenantID,
		CompanyID:      companyID,
		ReferenceType:  recordedAs,
		ReferenceID:    payment.ID,
		Notes:          notes,
		IdempotencyKey: keyPrefix + payment.ID,
	})
	if closedSessionCashConflict(err) {
		return nil
	}
	return err
}

func closedSessionCashConflict(err error) bool {
	if !apperr.IsConflict(err) {
		return false
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		return false
	}
	details, ok := appErr.Details.(map[string]any)
	return ok && details["reason"] == "session_not_open"
}

func (s *DefaultService) VoidPaymentAccounting(
	ctx context.Context,
	req types.VoidPaymentAccountingRequest,
) (*types.AccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.VoidPaymentAccounting")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "VoidPaymentAccounting")

	paymentID := req.PaymentID
	if paymentID == "" {
		return nil, apperr.Validation("payment_id is required")
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	tenantID := resolved.TenantID
	companyID := resolved.CompanyID

	financeRepo := s.financeRepo
	paymentNumber := ""
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "Void payment requested"
	}
	now := time.Now()
	journalID := ""

	if err := s.lockPaymentParties(ctx, tenantID, companyID, paymentID); err != nil {
		return nil, err
	}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		journalID = ""
		paymentNumber = ""

		if err := s.beforeVoidDeposit(txCtx, tenantID, companyID, paymentID); err != nil {
			return err
		}
		// Lock before reading payment fields so a concurrent edit or void cannot
		// make the reversal disagree with the stored payment.
		locked, lockErr := s.lockPaymentRow(txCtx, tenantID, companyID, paymentID)
		if lockErr != nil {
			return lockErr
		}
		if locked == nil {
			return apperr.NotFound("Payment", paymentID)
		}
		if conv.ToBool(locked["voided"]) || locked["voided_at"] != nil ||
			strings.EqualFold(crud.Stringify(locked["status"]), "voided") {
			return apperr.Validation("payment is already voided")
		}
		if !paymentVoidable(locked) {
			return apperr.Conflict("sale, refund and gift-card payments are undone by their sale, return or card")
		}
		if err := s.stopCardRefund(txCtx, locked); err != nil {
			return err
		}
		if err := s.refuseSisterPaymentVoid(txCtx, tenantID, companyID, paymentID); err != nil {
			return err
		}
		refund := isRefundPaymentType(crud.Stringify(locked["payment_type"]))
		if !refund {
			// The money a refund paid back of this payment already left.
			if err := s.refusePaidBackCredit(txCtx, tenantID, companyID, types.AllocationPayment, paymentID, "payment"); err != nil {
				return err
			}
		}
		payment, readErr := financeRepo.GetPaymentByID(txCtx, tenantID, companyID, paymentID)
		if readErr != nil {
			return fmt.Errorf("reload locked payment: %w", readErr)
		}
		if payment == nil {
			return apperr.NotFound("Payment", paymentID)
		}
		if payment.VoidedAt != nil || strings.EqualFold(strings.TrimSpace(payment.Status), "voided") {
			return apperr.Validation("payment is already voided")
		}
		paymentNumber = payment.PaymentNumber
		priorReversal, lookupErr := s.postedJournalByDedupeKey(txCtx, tenantID, companyID, documentJournalKey("payment_void", paymentID))
		if lookupErr != nil {
			return fmt.Errorf("reversal lookup: %w", lookupErr)
		}
		if priorReversal != nil {
			return apperr.Validation("payment is already voided")
		}

		original, lookupErr := s.postedPaymentJournal(txCtx, tenantID, companyID, paymentID)
		if lookupErr != nil {
			return lookupErr
		}

		// A payment that was never posted has nothing to reverse and was never
		// applied to its invoice: just mark it voided.
		if original != nil {
			reversalLines, linesErr := s.reversalLinesForJournal(txCtx, tenantID, companyID, original.ID)
			if linesErr != nil {
				return linesErr
			}
			if len(reversalLines) == 0 {
				return apperr.Validation("original payment journal has no ledger lines to reverse")
			}
			// The reversal is dated the day the cash left, even for an older payment.
			journal, err := s.postReversal(txCtx, tenantID, companyID, reversalLines, reversalPosting{
				created: now, date: s.voidDay(txCtx, companyID), referenceType: "payment", referenceID: paymentID,
				number: paymentNumber, key: documentJournalKey("payment_void", paymentID),
				description: fmt.Sprintf("Reversal journal for voided payment %s: %s", paymentNumber, reason),
			})
			if err != nil {
				return logging.LogAndReturn(txCtx, "finance.accounting.create_reversal_journal_failed", err)
			}
			journalID = journal.ID
		}

		voidedByID := ""
		if scope := tenant.FromContext(txCtx); scope.UserID != "" {
			voidedByID = scope.UserID
		}
		if err := financeRepo.UpdatePaymentStatus(txCtx, tenantID, companyID, paymentID, "voided", reason, true, voidedByID); err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "finance.accounting.update_payment_voided_failed", "finance.service.VoidPaymentAccounting", "update_payment", err)
		}
		if err := s.announceMove(txCtx, "Payment", paymentID, locked); err != nil {
			return err
		}

		// What the payment settled is owed again.
		if err := s.voidAllocations(txCtx, tenantID, companyID, types.AllocationPayment, paymentID); err != nil {
			return err
		}
		// The credit a refund paid back is open again.
		if refund {
			if err := s.restoreRefundedCredit(txCtx, tenantID, companyID, paymentID); err != nil {
				return err
			}
		}
		// A disbursement voided while it waited for its approvers closes their
		// request, as cancelling or deleting it does: nobody can decide it now.
		if err := route.CancelPendingApprovalWorkflow(txCtx, s.Repo(), paymentApprovalRecord(payment.PaymentType), paymentID); err != nil {
			return err
		}
		if strings.EqualFold(payment.PaymentType, "customer_settlement") {
			if err := s.reverseSettlementStatement(txCtx, tenantID, companyID, payment, reason); err != nil {
				return err
			}
			if err := s.reversePaymentDrawer(txCtx, tenantID, companyID, payment); err != nil {
				return err
			}
		} else if strings.EqualFold(payment.PaymentType, "store_credit_deposit") {
			credit := pluginkit.CustomerCreditFromRegistry(s.deps.Registry)
			if _, err := credit.RedeemStoreCredit(txCtx, plugincaps.StoreCreditRequest{
				TenantID: tenantID, CompanyID: companyID, CustomerID: payment.CustomerID,
				Amount: payment.Amount, ReferenceType: "payment_void", ReferenceID: paymentID,
				ReferenceNumber: paymentNumber, TransactionType: "deposit_void",
				PaymentMethod: payment.PaymentMethod, Notes: reason,
			}); err != nil {
				return err
			}
			if err := s.reversePaymentDrawer(txCtx, tenantID, companyID, payment); err != nil {
				return err
			}
		}
		if err := s.afterVoidDeposit(txCtx, tenantID, companyID, payment); err != nil {
			return err
		}
		return s.refreshPartyBalances(txCtx, tenantID, companyID, payment.CustomerID, payment.SupplierID, false)
	})

	if err != nil {
		return nil, err
	}

	msg := fmt.Sprintf("Payment %s voided successfully with reversal journal %s", paymentNumber, journalID)
	if journalID == "" {
		msg = fmt.Sprintf("Payment %s voided; it was never posted, so no reversal was needed", paymentNumber)
	}
	return &types.AccountingResponse{
		Success:   true,
		JournalID: journalID,
		Message:   msg,
	}, nil
}

// paymentVoidable reports a payment voidPaymentAccounting may void: finance's
// own receipts and disbursements, the customer settlements and store-credit
// deposits whose statement, drawer and credit it reverses, the refunds of credit
// balances, whose credit it restores, and the deposits of orders and what was
// refunded of them.
func paymentVoidable(row map[string]any) bool {
	switch lowerStatus(row["payment_type"]) {
	case "customer_settlement", "store_credit_deposit", types.PaymentTypeCustomerRefund, types.PaymentTypeSupplierRefund,
		types.PaymentTypeCustomerDeposit, types.PaymentTypeDepositRefund:
		return true
	}
	return checkGenericPayment(row) == nil
}

// reversalLinesForJournal mirrors a posted journal's ledger lines (debits
// become credits and vice versa) so a reversal hits exactly the accounts the
// original posting used, even if the payment method or account mapping has
// changed since.
func (s *DefaultService) reversalLinesForJournal(ctx context.Context, tenantID, companyID, journalID string) ([]types.TransactionLedger, error) {
	rows, err := s.journalLines(ctx, tenantID, companyID, journalID)
	if err != nil {
		return nil, err
	}
	out := make([]types.TransactionLedger, 0, len(rows))
	fallbackNote := ""
	for _, r := range rows {
		debit := conv.ToFloat64(r["debit"])
		credit := conv.ToFloat64(r["credit"])
		if debit == 0 && credit == 0 {
			continue
		}
		// The ledger reads "Reversal: <the original line's memo>", or names the
		// original journal by its number, never by its id.
		note := strings.TrimSpace(crud.Stringify(r["notes"]))
		if note != "" {
			note = "Reversal: " + note
		} else {
			if fallbackNote == "" {
				fallbackNote = "Reversal of journal " + s.journalNumberOrID(ctx, journalID)
			}
			note = fallbackNote
		}
		out = append(out, types.TransactionLedger{
			AccountID:    crud.Stringify(r["account_id"]),
			AccountType:  crud.Stringify(r["account_type"]),
			CustomerID:   crud.Stringify(r["customer_id"]),
			SupplierID:   crud.Stringify(r["supplier_id"]),
			CostCenterID: crud.Stringify(r["cost_center_id"]),
			Debit:        credit,
			Credit:       debit,
			Status:       "posted",
			Notes:        note,
		})
	}
	return out, nil
}

// journalNumberOrID is a journal's number (JRN-000042), or its id when it has
// none or cannot be read.
func (s *DefaultService) journalNumberOrID(ctx context.Context, journalID string) string {
	row, err := s.Repo().Get(ctx, "JournalEntry", journalID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "finance.accounting.lookup_journal_number_failed",
				logging.ErrorAttr(err),
				slog.String("journal_id", journalID),
			)
		}
		return journalID
	}
	if row != nil {
		if n := strings.TrimSpace(crud.Stringify(row["journal_number"])); n != "" {
			return n
		}
	}
	return journalID
}
