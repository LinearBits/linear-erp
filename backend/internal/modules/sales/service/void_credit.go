package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// restoreVoidGiftCards credits back every gift-card charge the sale made. The
// giftcards module owns the ledger (REDEEM rows referencing "<saleID>" or
// "<saleID>:<cardID>") and the card status rules.
func (s *DefaultService) restoreVoidGiftCards(ctx context.Context, tenantID, companyID, saleID string, sale map[string]any, tenders []voidTender) error {
	_, err := s.giftCards.RefundCharges(ctx, tenantID, companyID, "sale", saleID)
	if appIsOff(err) {
		if saleChargedGiftCards(sale, tenders) {
			return voidNeedsApp("Gift cards")
		}
		return nil
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.giftcard.void_refund_failed", "sales.service", "void_giftcard", err)
	}
	return nil
}

// restoreStoreCredit gives back the store credit a voided sale spent. The
// customers module restores store_credit_balance and writes the
// store_credit_void_reversal row, idempotent on ("sale_void", saleID).
func (s *DefaultService) restoreStoreCredit(
	ctx context.Context,
	_ plugincaps.CRUDPort,
	tenantID, companyID, saleID, customerID string,
	tenders []voidTender,
	_ time.Time,
) error {
	if customerID == "" {
		return nil
	}
	var amount float64
	for _, t := range tenders {
		if tender.Classify(t.Method) == tender.StoreCredit && t.Amount > 0 {
			amount += t.Amount
		}
	}
	if amount <= 0 {
		return nil
	}
	credit := s.customerCredit
	if credit == nil {
		return apperr.Internal("customer credit port not available for store credit restore", nil)
	}
	if _, err := credit.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		TenantID:        tenantID,
		CompanyID:       companyID,
		CustomerID:      customerID,
		Amount:          amount,
		ReferenceType:   "sale_void",
		ReferenceID:     saleID,
		TransactionType: "store_credit_void_reversal",
		PaymentMethod:   "store_credit",
		Notes:           "Store credit restored on void",
	}); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.op.failed",
			"sales.service",
			"op",
			fmt.Errorf("restore store credit: %w", err),
		)
	}
	return nil
}

func (s *DefaultService) reverseCustomerCredit(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, customerID string,
	now time.Time,
) error {
	if customerID == "" {
		return nil
	}
	txns, err := listAllRows(ctx, repo, "CustomerTransaction", map[string]any{
		"reference_id":     saleID,
		"reference_type":   "sale",
		"transaction_type": "charge",
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"__skip_total":     true,
	})
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.op.failed",
			"sales.service",
			"op",
			fmt.Errorf("list customer transactions: %w", err),
		)
	}
	// The sale's invoice is voided: the customer's receivable follows.
	var chargedAmount float64
	for _, txn := range txns {
		if amount := conv.ToFloat64(txn["amount"]); amount > 0 {
			chargedAmount += amount
		}
	}
	if chargedAmount <= 0 {
		return nil
	}
	newBalance, err := s.receivables.RefreshCustomerBalance(ctx, customerID, false)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.op.failed", "sales.service", "op", fmt.Errorf("refresh customer balance: %w", err))
	}
	reversalData := map[string]any{
		"id":               uuid.New().String(),
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"customer_id":      customerID,
		"transaction_type": "void_reversal",
		"reference_type":   "account_sale_void",
		"reference_id":     saleID,
		"amount":           -chargedAmount,
		"balance_after":    newBalance,
		"notes":            "Void reversal",
		"created_at":       now,
		"updated_at":       now,
	}
	if _, err := createRecord(ctx, repo, "CustomerTransaction", reversalData); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.op.failed",
			"sales.service",
			"op",
			fmt.Errorf("customer transaction reversal: %w", err),
		)
	}
	return nil
}
