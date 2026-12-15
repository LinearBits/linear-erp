package service

import (
	"context"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// postSettlementJournal posts Dr the tender's account (the same account a
// sale taken with that tender debits: drawer cash, card clearing, bank), Cr
// accounts receivable. Tenants without the finance module keep no ledger, so
// nothing is posted for them.
func (s *DefaultService) postSettlementJournal(
	ctx context.Context,
	companyID, paymentID, method string,
	amount decimal.Decimal,
) (string, error) {
	if !amount.IsPositive() {
		return "", nil
	}
	value := amount.InexactFloat64()
	return s.postJournal(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   companyID,
		Date:        companyFiscalDate(ctx, s.deps.CRUD, companyID),
		Description: "Customer account settlement",
		Lines: []plugincaps.JournalLine{
			{AccountID: saleTenderAccount(method), Debit: value, Description: "Customer settlement received"},
			{AccountID: saleAcctReceivable, Credit: value, Description: "Customer settlement applied to receivable"},
		},
		DedupeKey:     "customer-settlement:" + paymentID,
		ReferenceType: "payment",
		ReferenceID:   paymentID,
		JournalType:   "payment",
	})
}

// recordPaymentCash records money received at a POS register in its drawer.
func (s *DefaultService) recordPaymentCash(
	ctx context.Context,
	req types.SettleCustomerDueRequest,
	tenantID, companyID, paymentID, method, paymentType string,
	amount decimal.Decimal,
) error {
	if req.RegisterID == "" || !sale.IsCashMethod(method) {
		return nil
	}
	notes, keyPrefix := "Customer account settlement", "settle-cash:"
	if paymentType == "store_credit_deposit" {
		notes, keyPrefix = "Store credit deposit", "store-credit-cash:"
	}
	if _, err := s.posOps.AdjustRegisterCash(ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID:     req.RegisterID,
		SessionID:      req.SessionID,
		Type:           "pay_in",
		Amount:         amount.InexactFloat64(),
		Reason:         paymentType,
		TenantID:       tenantID,
		CompanyID:      companyID,
		ReferenceType:  paymentType,
		ReferenceID:    paymentID,
		Notes:          notes,
		IdempotencyKey: keyPrefix + paymentID,
	}); err != nil {
		return err
	}
	return nil
}
