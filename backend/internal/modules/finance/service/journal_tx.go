package service

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (s *DefaultService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.txMgr.WithTx(ctx, fn)
}

// lockCustomerBeforeJournal locks the customer whose money a journal is about,
// when the journal is one step of a larger transaction. Such a step takes the
// company's turn to post for the rest of it, and an invoice or an order takes
// that turn with its customer and goods already locked: so does this.
func (s *DefaultService) lockCustomerBeforeJournal(ctx context.Context, customerID string) error {
	if db.TxFromContext(ctx) == nil {
		return nil
	}
	return s.lockInvoiceCustomer(ctx, map[string]any{"customer_id": customerID})
}

// lockPaymentParties does that for a payment, after the invoice it is for and
// that invoice's order, as voiding an invoice locks them.
func (s *DefaultService) lockPaymentParties(ctx context.Context, tenantID, companyID, paymentID string) error {
	if db.TxFromContext(ctx) == nil {
		return nil
	}
	payment, err := s.payments.Repo().Get(ctx, "Payment", paymentID)
	if apperr.IsNotFound(err) || (err == nil && payment == nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load payment: %w", err)
	}
	customerID := conv.AsString(payment["customer_id"])
	if conv.AsString(payment["reference_type"]) == "invoice" && conv.AsString(payment["reference_id"]) != "" {
		invoice, err := s.lockInvoiceRow(ctx, tenantID, companyID, conv.AsString(payment["reference_id"]))
		if err != nil {
			return err
		}
		if invoice != nil {
			if _, err := s.lockLinkedSalesOrder(ctx, invoice); err != nil {
				return err
			}
			customerID = conv.AsString(invoice["customer_id"])
		}
	}
	return s.lockCustomerBeforeJournal(ctx, customerID)
}

// withJournalPostingTx runs ledger mutations under SERIALIZABLE isolation so concurrent
// journal postings cannot drift balances (ERP-A-03 / finance.journal.isolation).
func (s *DefaultService) withJournalPostingTx(ctx context.Context, fn db.TxFunc) error {
	err := s.txMgr.WithSerializableTx(ctx, fn)
	if db.TxFromContext(ctx) != nil || !pgerr.IsUniqueViolationOf(err, "ux_journals_dedupe_key") {
		return err
	}
	// The failed transaction has rolled back; the winner is visible to the
	// shared dedupe check when the callback runs again.
	return s.txMgr.WithSerializableTx(ctx, fn)
}
