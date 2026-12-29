package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) ProcessPaymentAccounting(
	ctx context.Context,
	req types.ProcessPaymentAccountingRequest,
) (*types.AccountingResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProcessPaymentAccounting")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "ProcessPaymentAccounting")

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
	var journalID string

	if err := s.lockPaymentParties(ctx, tenantID, companyID, paymentID); err != nil {
		return nil, err
	}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		journalID = uuid.New().String()

		// Lock before reading posting fields so a concurrent edit or void cannot
		// make the journal disagree with the payment. This also serialises
		// concurrent postings of the same payment.
		locked, lockErr := s.lockPaymentRow(txCtx, tenantID, companyID, paymentID)
		if lockErr != nil {
			return lockErr
		}
		if locked == nil {
			return apperr.NotFound("Payment", paymentID)
		}
		if err := requirePostablePaymentRow(locked); err != nil {
			return err
		}
		payment, err := financeRepo.GetPaymentByID(txCtx, tenantID, companyID, paymentID)
		if err != nil {
			return fmt.Errorf("reload locked payment: %w", err)
		}
		if payment == nil {
			return apperr.NotFound("Payment", paymentID)
		}
		if err := requirePostablePayment(payment); err != nil {
			return err
		}

		// Idempotency check: if a journal already exists for this payment, reuse it and skip re-posting.
		existingPaymentJournal, idempotencyErr := s.postedJournalByDedupeKey(txCtx, tenantID, companyID, documentJournalKey("payment", paymentID))
		if idempotencyErr != nil {
			return fmt.Errorf("idempotency check: %w", idempotencyErr)
		}
		if existingPaymentJournal != nil {
			journalID = existingPaymentJournal.ID
			return nil
		}

		amount := payment.Amount
		paymentNumber := payment.PaymentNumber
		isDisbursement := isDisbursementPayment(payment)
		cashAccount, cashAccountType, err := s.paymentCashAccount(txCtx, tenantID, companyID, payment, isDisbursement)
		if err != nil {
			return err
		}
		var counterAccount, counterAccountType string
		if isDisbursement {
			counterAccount, err = s.postingAccount(txCtx, tenantID, companyID, "accounts_payable")
			if err != nil {
				return logging.LogInfraErrorAndReturn(txCtx, "finance.accounting.resolve_ap_account_failed", "finance.service.ProcessPaymentAccounting", "resolve_account", err)
			}
			counterAccountType = "accounts_payable"
		} else {
			counterAccount, err = s.postingAccount(txCtx, tenantID, companyID, "accounts_receivable")
			if err != nil {
				return logging.LogInfraErrorAndReturn(txCtx, "finance.accounting.resolve_ar_account_failed", "finance.service.ProcessPaymentAccounting", "resolve_account", err)
			}
			counterAccountType = "accounts_receivable"
		}
		now := time.Now()
		postingDate := now
		if payment.PaidAt != nil && !payment.PaidAt.IsZero() {
			postingDate = *payment.PaidAt
		}
		// The rate of the day the journal is dated (persistJournal applies the same rule).
		fx, err := s.documentFXFor(txCtx, tenantID, companyID, payment.Currency, s.accountingDay(txCtx, companyID, postingDate, true), "Payment "+paymentNumber)
		if err != nil {
			return err
		}

		// A payment applied to an invoice relieves the receivable/payable at
		// the rate the invoice was booked at; the difference from the cash
		// value at today's rate is a realized exchange gain or loss.
		// Tax deducted at source settles like cash but goes to its own account.
		settledAmount := fx.toBase(amount)
		cashAmount := settledAmount
		if payment.WithholdingAmount > 0 {
			cashAmount = fx.toBase(money.Round(amount-payment.WithholdingAmount, money.MaxDecimals))
		}
		withheldAmount := fx.roundBase(settledAmount - cashAmount)
		counterAmount := settledAmount
		// A customer receipt settles the customer's open invoices: the one it
		// names first (up to its balance), then the rest oldest due first;
		// what is left stays on the account as a credit.
		receipt := !isDisbursement && payment.PaymentType == "receipt" && payment.CustomerID != ""
		applyToOpenInvoices := receipt
		if lowerStatus(payment.ReferenceType) == "invoice" {
			invRaw, err := s.lockPaymentInvoice(txCtx, tenantID, companyID, payment, isDisbursement)
			if err != nil {
				return err
			}
			rate, err := paymentInvoiceRate(fx, invRaw)
			if err != nil {
				return err
			}
			paidBefore, err := invoiceSettlementAmount(invRaw, "amount_paid")
			if err != nil {
				return err
			}
			take := amount
			applyToOpenInvoices = false
			if !isDisbursement && payment.PaymentType == "receipt" {
				due, err := invoiceSettlementAmount(invRaw, "balance_due")
				if err != nil {
					return err
				}
				if exceedsAlloc(amount, due, invRaw) && invoiceStatusAcceptsPayment(crud.Stringify(invRaw["status"])) {
					take, applyToOpenInvoices = roundAlloc(due, invRaw), true
				}
			}
			if take > 0 {
				// A receipt dated before its invoice settles it from the day
				// the invoice exists, as one applied later does.
				if _, err := s.allocate(txCtx, tenantID, companyID, invRaw, types.AllocationPayment, paymentID, take, notBeforeInvoice(postingDate, invRaw), ""); err != nil {
					return err
				}
			}
			if fx.Foreign {
				// Relieve cumulatively (paid-after less paid-before, each at
				// the invoice rate) so partial payments that settle the invoice
				// relieve exactly the base amount it was booked at, with no
				// rounding cent left on AR/AP. What the invoice did not take
				// is credited at the payment's rate.
				counterAmount = fx.roundBase(fx.roundBase((paidBefore+take)*rate) - fx.roundBase(paidBefore*rate))
				if take < amount {
					counterAmount = fx.roundBase(counterAmount + settledAmount - fx.toBase(take))
				}
			}
		}
		if fx.Foreign {
			ratePatch := map[string]any{"exchange_rate": fx.Rate}
			if _, err := s.payments.Repo().Update(txCtx, "Payment", paymentID, ratePatch); err != nil {
				return fmt.Errorf("record payment exchange rate: %w", err)
			}
			if err := crud.PublishUpdated(rulehooks.Settled(txCtx), "Payment", paymentID, nil, ratePatch); err != nil {
				return fmt.Errorf("announce payment exchange rate: %w", err)
			}
		}
		if payment.PaidAt == nil || payment.PaidAt.IsZero() {
			// Paid the day it is journaled: open items and the payments list
			// date a payment by paid_at.
			paidPatch := map[string]any{"paid_at": postingDate}
			if _, err := s.payments.Repo().Update(txCtx, "Payment", paymentID, paidPatch); err != nil {
				return fmt.Errorf("record payment date: %w", err)
			}
			if err := crud.PublishUpdated(rulehooks.Settled(txCtx), "Payment", paymentID, nil, paidPatch); err != nil {
				return fmt.Errorf("announce payment date: %w", err)
			}
		}

		cashEntry := types.TransactionLedger{AccountID: cashAccount, AccountType: cashAccountType, Status: "posted"}
		counterEntry := types.TransactionLedger{AccountID: counterAccount, AccountType: counterAccountType, Status: "posted"}
		if isDisbursement {
			// Outbound: Debit Accounts Payable, Credit Cash/Bank.
			counterEntry.Debit = counterAmount
			counterEntry.SupplierID = payment.SupplierID
			counterEntry.Notes = "AP debit for payment " + paymentNumber
			cashEntry.Credit = cashAmount
			cashEntry.Notes = "Cash/bank credit for payment " + paymentNumber
		} else {
			// Inbound: Debit Cash/Bank, Credit Accounts Receivable.
			cashEntry.Debit = cashAmount
			cashEntry.Notes = "Cash/bank debit for payment " + paymentNumber
			counterEntry.Credit = counterAmount
			counterEntry.CustomerID = payment.CustomerID
			counterEntry.Notes = "AR credit for payment " + paymentNumber
		}
		// The cheque or transfer number is what the bank statement shows.
		if payment.ReferenceNumber != "" {
			cashEntry.Notes += " (" + payment.ReferenceNumber + ")"
		}
		ledgerEntries := []types.TransactionLedger{cashEntry, counterEntry}
		if payment.WithholdingAmount > 0 {
			withheld, err := s.withholdingEntry(txCtx, tenantID, companyID, payment, isDisbursement, withheldAmount)
			if err != nil {
				return err
			}
			ledgerEntries = append(ledgerEntries, withheld)
			if err := s.numberWithholdingCertificate(txCtx, tenantID, companyID, payment, isDisbursement, postingDate); err != nil {
				return err
			}
		}
		var debits, credits float64
		for _, e := range ledgerEntries {
			debits += e.Debit
			credits += e.Credit
		}
		if diff := fx.roundBase(debits - credits); diff != 0 {
			fxAccount, err := s.postingAccount(txCtx, tenantID, companyID, "exchange_gain_loss")
			if err != nil {
				return err
			}
			fxEntry := types.TransactionLedger{AccountID: fxAccount, AccountType: "exchange_gain_loss", Status: "posted",
				Notes: "Realized exchange difference for payment " + paymentNumber}
			if diff > 0 {
				fxEntry.Credit = diff
			} else {
				fxEntry.Debit = -diff
			}
			ledgerEntries = append(ledgerEntries, fxEntry)
		}
		var journalTotal float64
		for _, e := range ledgerEntries {
			journalTotal += e.Debit
		}

		journal := &types.Journal{
			BaseModel: types.BaseModel{
				ID:        journalID,
				TenantID:  tenantID,
				CompanyID: companyID,
				CreatedAt: now,
				UpdatedAt: now,
			},
			JournalType:     "payment",
			Status:          "posted",
			ReferenceType:   "payment",
			ReferenceID:     paymentID,
			DedupeKey:       documentJournalKey("payment", paymentID),
			ReferenceNumber: paymentNumber,
			TotalDebit:      journalTotal,
			TotalCredit:     journalTotal,
			IsAutoGenerated: true,
			Description:     "Auto-generated journal for payment " + paymentNumber,
			Notes:           fx.note(),
			JournalDate:     &postingDate,
		}
		stampLedgerLines(ledgerEntries, journal)

		if err := s.persistJournal(txCtx, journal, ledgerEntries); err != nil {
			return fmt.Errorf("create journal with entries: %w", err)
		}
		journalID = journal.ID

		if applyToOpenInvoices {
			if _, _, err := s.AllocatePaymentToOpenInvoices(txCtx, paymentID); err != nil {
				return err
			}
		}
		if err := s.refreshPartyBalances(txCtx, tenantID, companyID, payment.CustomerID, payment.SupplierID, false); err != nil {
			return err
		}
		// Money in is a payment received; money out to a supplier is sent.
		postedEvent := events.PaymentReceived
		if isDisbursement {
			postedEvent = events.PaymentSent
		}
		if err := s.payments.PublishEventTx(txCtx, postedEvent, tenantID, companyID, paymentID, map[string]any{
			"id": paymentID, "payment_number": paymentNumber, "payment_type": payment.PaymentType,
			"direction": payment.Direction, "amount": amount, "currency": payment.Currency,
			"payment_method": payment.PaymentMethod, "customer_id": payment.CustomerID, "supplier_id": payment.SupplierID,
			"customer_name": locked["customer_name"], "supplier_name": locked["supplier_name"],
			"reference_type": payment.ReferenceType, "reference_id": payment.ReferenceID,
			"reference_number": payment.ReferenceNumber, "withholding_amount": payment.WithholdingAmount,
		}); err != nil {
			return fmt.Errorf("publish payment posted event: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, s.LogInfraError(ctx, "payment_accounting", err)
	}

	logging.LogAuditTrail(
		ctx, "finance.payment_accounting.processed", "JournalEntry", journalID, "post_payment_journal",
		slog.String("payment_id", paymentID),
	)
	return &types.AccountingResponse{Success: true, JournalID: journalID}, nil
}

// postablePaymentStatuses are the payment states that represent money that
// actually moved; pending, failed, cancelled, refunded and voided payments
// must not reach the ledger or reduce an invoice.
func paymentStatusPostable(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "completed")
}

func requirePostablePayment(p *types.Payment) error {
	if p.VoidedAt != nil || strings.EqualFold(strings.TrimSpace(p.Status), "voided") {
		return apperr.Validation("payment is voided")
	}
	if !paymentStatusPostable(p.Status) {
		return apperr.Validation(fmt.Sprintf("payment status %q cannot be posted; only completed payments are journaled", p.Status))
	}
	if p.Amount <= 0 || math.IsNaN(p.Amount) || math.IsInf(p.Amount, 0) {
		return apperr.Validation("payment amount must be positive")
	}
	if lowerStatus(p.ReferenceType) == "invoice" && strings.TrimSpace(p.ReferenceID) == "" {
		return apperr.Validation("invoice payment requires reference_id")
	}
	return nil
}

func requirePostablePaymentRow(row map[string]any) error {
	if row == nil {
		return nil
	}
	if conv.ToBool(row["voided"]) || row["voided_at"] != nil {
		return apperr.Validation("payment is voided")
	}
	if st := crud.Stringify(row["status"]); st != "" && !paymentStatusPostable(st) {
		return apperr.Validation(fmt.Sprintf("payment status %q cannot be posted; only completed payments are journaled", st))
	}
	_, err := unappliedPaymentAmount(row, 0)
	return err
}

// lockPaymentRow takes a row lock on the payment for the rest of the posting
// transaction. Nil when the row is not visible through the generic port.
func (s *DefaultService) lockPaymentRow(ctx context.Context, tenantID, companyID, paymentID string) (map[string]any, error) {
	rows, _, err := s.payments.Repo().ListForUpdate(ctx, "Payment", map[string]any{
		"id":           paymentID,
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock payment: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

var payableInvoiceStatuses = []string{"sent", "partially_paid", "overdue"}

// invoiceStatusAcceptsPayment reports whether an invoice is issued and open.
func invoiceStatusAcceptsPayment(status string) bool {
	return slices.Contains(payableInvoiceStatuses, strings.ToLower(strings.TrimSpace(status)))
}

// lockPaymentInvoice locks the invoice a payment is for and checks the
// payment may settle it.
func (s *DefaultService) lockPaymentInvoice(
	txCtx context.Context,
	tenantID, companyID string,
	payment *types.Payment,
	isDisbursement bool,
) (map[string]any, error) {
	referenceID := strings.TrimSpace(payment.ReferenceID)
	invRaw, err := s.lockInvoiceRow(txCtx, tenantID, companyID, referenceID)
	if err != nil {
		return nil, err
	}
	if invRaw == nil {
		return nil, apperr.NotFound("Invoice", referenceID)
	}
	invKind := invoicekind.Classify(crud.Stringify(invRaw["invoice_type"]))
	if invKind.IsCredit() {
		return nil, apperr.Validation("payments cannot be applied to credit notes")
	}
	if (invKind == invoicekind.Purchase) != isDisbursement {
		return nil, apperr.Validation("payment direction does not match the invoice type")
	}
	// A payment for an invoice is from (or to) the invoice's party: one that
	// names no party takes the invoice's; one that names another is refused.
	customerID, supplierID := crud.Stringify(invRaw["customer_id"]), crud.Stringify(invRaw["supplier_id"])
	if invKind == invoicekind.Purchase {
		customerID = ""
	} else {
		supplierID = ""
	}
	if (payment.CustomerID != "" && payment.CustomerID != customerID) || (payment.SupplierID != "" && payment.SupplierID != supplierID) {
		return nil, apperr.Validation("the payment's customer or supplier is not the invoice's")
	}
	if payment.CustomerID != customerID || payment.SupplierID != supplierID {
		patch := map[string]any{}
		if customerID != "" {
			patch["customer_id"] = customerID
		}
		if supplierID != "" {
			patch["supplier_id"] = supplierID
		}
		if _, err := s.payments.Repo().Update(txCtx, "Payment", payment.ID, patch); err != nil {
			return nil, fmt.Errorf("record payment party: %w", err)
		}
		if err := crud.PublishUpdated(rulehooks.Settled(txCtx), "Payment", payment.ID, nil, patch); err != nil {
			return nil, fmt.Errorf("announce payment party: %w", err)
		}
		payment.CustomerID, payment.SupplierID = customerID, supplierID
	}
	return invRaw, nil
}

// isDisbursementPayment reports a payment going out (debit AP / credit cash)
// rather than coming in (debit cash / credit AR).
func isDisbursementPayment(p *types.Payment) bool {
	return p.Direction == paymentflow.Out
}

// paymentCashAccount is the account a payment's money goes into or comes out
// of, and its kind: the account the payment names, otherwise the posting
// account of its method.
func (s *DefaultService) paymentCashAccount(ctx context.Context, tenantID, companyID string, payment *types.Payment, isDisbursement bool) (string, string, error) {
	symbol, err := paymentMethodPostingSymbol(payment.PaymentMethod)
	if err != nil {
		return "", "", err
	}
	if ref := strings.TrimSpace(payment.PaymentAccountID); ref != "" {
		account, err := s.paymentMoneyAccount(ctx, tenantID, companyID, ref, isDisbursement)
		if err != nil {
			return "", "", err
		}
		return crud.Stringify(account["id"]), accountSubtype(account), nil
	}
	account, err := s.postingAccount(ctx, tenantID, companyID, symbol)
	if err != nil {
		return "", "", logging.LogInfraErrorAndReturn(ctx, "finance.accounting.resolve_cash_account_failed", "finance.service.ProcessPaymentAccounting", "resolve_account", err)
	}
	return account, symbol, nil
}

// paymentMethodPostingSymbol is the posting account a payment method settles
// through: cash into the cash account, cards and wallets into card clearing,
// transfers and cheques into the bank.
func paymentMethodPostingSymbol(method string) (string, error) {
	switch tender.Classify(method) {
	case tender.Cash:
		return "cash", nil
	case tender.Card:
		return "card_clearing", nil
	case tender.Bank:
		return "bank", nil
	}
	return "", apperr.Validation(fmt.Sprintf("payment method %q is not paid through cash, card or bank", method))
}
