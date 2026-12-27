package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func parseSaleTenderEffectDetails(PaymentDetails []byte) (saleTenderEffectDetails, error) {
	var details saleTenderEffectDetails
	if len(PaymentDetails) > 0 && string(PaymentDetails) != "null" {
		if err := json.Unmarshal(PaymentDetails, &details); err != nil {
			return saleTenderEffectDetails{}, fmt.Errorf("unmarshal payment details: %w", err)
		}
	}
	return details, nil
}

func (s *DefaultService) applyCustomerTenderEffects(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
) error {
	if err := s.claimExchangeCredit(ctx, repo, p); err != nil {
		return err
	}
	if p.CustomerID == "" && len(p.PaymentDetails) == 0 && p.PaymentMethod != "gift_card" {
		return nil
	}
	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return apperr.BadRequest("invalid payment details")
	}

	charges, err := saleGiftCardCharges(details, int32(money.Decimals(p.Currency)))
	if err != nil {
		return err
	}
	if p.PaymentMethod == "gift_card" && len(charges) == 0 {
		return apperr.Validation("gift card payment method selected but no gift card details scanned/provided")
	}
	for _, split := range details.Splits {
		if strings.TrimSpace(strings.ToLower(split.Method)) == "gift_card" && len(charges) == 0 {
			return apperr.Validation("gift card split payment method selected but no gift card details scanned/provided")
		}
	}

	if err := s.applyGiftCardRedemptions(ctx, p, charges); err != nil {
		return err
	}
	if p.CustomerID == "" {
		return nil
	}
	if err := s.applyStoreCreditRedemptions(ctx, repo, p, resolvedStoreCreditAmounts(p)); err != nil {
		return err
	}
	if details.Loyalty.PointsRedeemed > 0 {
		if err := s.loyaltyPoints.RedeemPoints(ctx, p.TenantID, p.CustomerID, details.Loyalty.PointsRedeemed, "sale", p.SaleID); err != nil {
			return err
		}
	}
	// Points earned by the sale are awarded by the loyalty module's
	// SaleCreated subscriber.
	return nil
}

// giftCardCharge is what the sale redeems from one card, in whole cents.
type giftCardCharge struct {
	cardID string
	amount decimal.Decimal
}

// saleGiftCardCharges groups the sale's gift card redemptions per card, each
// rounded to cents: the cards are charged exactly what the tender records.
func saleGiftCardCharges(details saleTenderEffectDetails, decimals int32) ([]giftCardCharge, error) {
	var out []giftCardCharge
	index := map[string]int{}
	for _, r := range details.GiftCards {
		cardID := strings.TrimSpace(r.CardID)
		if cardID == "" {
			return nil, apperr.Validation("each gift card redemption needs the card_id its PIN check returned")
		}
		amount := decimal.NewFromFloat(r.Amount).Round(decimals)
		if !amount.IsPositive() {
			return nil, apperr.Validation("a gift card redemption amount must be positive")
		}
		if i, ok := index[cardID]; ok {
			out[i].amount = out[i].amount.Add(amount)
			continue
		}
		index[cardID] = len(out)
		out = append(out, giftCardCharge{cardID: cardID, amount: amount})
	}
	return out, nil
}

// applyGiftCardRedemptions charges each card inside the sale transaction with
// the redemption token its PIN check issued (reference "<sale>:<card>").
func (s *DefaultService) applyGiftCardRedemptions(ctx context.Context, p saleParams, charges []giftCardCharge) error {
	if len(charges) == 0 {
		return nil
	}
	tier := ""
	if ownRule(ctx, giftCardRulesLogicKey) {
		var err error
		if tier, err = customerLoyaltyTier(ctx, s.Repo(), p.TenantID, p.CompanyID, p.CustomerID); err != nil {
			return err
		}
	}
	for _, charge := range charges {
		amount := charge.amount.InexactFloat64()
		if allowed, used, reason := evaluatePromotionsGiftCardRules(ctx, amount, p.Total.InexactFloat64(), tier); used && !allowed {
			msg := "gift card redemption blocked by promotion policy"
			if reason != "" {
				msg += ": " + reason
			}
			return logicinvoke.Refused(ctx, giftCardRulesLogicKey, apperr.Validation(msg))
		}
		token := strings.TrimSpace(p.GiftCardTokens[charge.cardID])
		err := s.giftCards.ChargeByID(ctx, p.TenantID, p.CompanyID, charge.cardID, token, amount, "sale", p.SaleID+":"+charge.cardID)
		if err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx,
				"sales.giftcard.charge_failed",
				"sales.service",
				"gift_card_redeem",
				err,
			)
		}
	}
	return nil
}

func (s *DefaultService) applyStoreCreditRedemptions(
	ctx context.Context,
	_ plugincaps.CRUDPort,
	p saleParams,
	amounts []float64,
) error {
	total := decimal.Zero
	for _, amount := range amounts {
		if amount > 0 {
			total = total.Add(decimal.NewFromFloat(amount))
		}
	}
	if !total.IsPositive() {
		return nil
	}
	credit := s.customerCredit
	if credit == nil {
		return apperr.Internal("customer credit port not available for store credit", nil)
	}
	// Store credit is spent from the customer's store_credit_balance only; it
	// never pays down (or is funded by) the receivable. The customers module
	// writes the store_credit_redemption ledger row in its own reference namespace.
	if _, err := credit.RedeemStoreCredit(ctx, plugincaps.StoreCreditRequest{
		TenantID:        p.TenantID,
		CompanyID:       p.CompanyID,
		CustomerID:      p.CustomerID,
		Amount:          total.Round(4).InexactFloat64(),
		ReferenceType:   plugincaps.StoreCreditSaleReferenceType,
		ReferenceID:     p.SaleID,
		ReferenceNumber: p.InvoiceNumber,
		TransactionType: "store_credit_redemption",
		PaymentMethod:   "store_credit",
		PerformedBy:     p.CashierID,
		Notes:           "Store credit redeemed on sale " + p.InvoiceNumber,
	}); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.customer_transaction.store_credit_insufficient",
			"sales.service",
			"store_credit",
			err,
		)
	}
	return nil
}

// createCustomerCharge records a CustomerTransaction when the sale is charged
// to the customer's account. Returns error to fail the transaction if the
// charge cannot be recorded, preventing financial inconsistency.
func (s *DefaultService) createCustomerCharge(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
) error {
	if p.CustomerID == "" || p.AmountToAcct.LessThanOrEqual(decimal.NewFromFloat(0)) {
		return nil
	}
	tx := types.CustomerTransaction{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  p.TenantID,
			CompanyID: p.CompanyID,
			CreatedAt: p.Now,
			UpdatedAt: p.Now,
		},
		CustomerID:      p.CustomerID,
		TransactionType: "charge",
		ReferenceType:   "sale",
		ReferenceID:     p.SaleID,
		PaymentMethod:   p.PaymentMethod,
		PerformedBy:     p.CashierID,
		Amount:          p.AmountToAcct.InexactFloat64(),
		Notes:           "Charged to account from sale " + p.InvoiceNumber,
	}
	// The sale's invoice carries what was charged to account; the customer's
	// receivable follows from it, and must stay within the credit limit unless
	// the company's own rule let the charge through.
	newBalance, err := s.receivables.RefreshCustomerBalance(ctx, p.CustomerID, p.CreditRuledAt == nil)
	if err != nil {
		if apperr.IsBadRequest(err) {
			return err
		}
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.customer_transaction.balance_update_failed",
			"sales.service",
			"customer_charge",
			err,
		)
	}
	if err := s.recheckAccountCredit(ctx, p, newBalance); err != nil {
		return err
	}
	tx.BalanceAfter = newBalance
	txMap := map[string]any{
		"id":               tx.ID,
		"tenant_id":        tx.TenantID,
		"company_id":       tx.CompanyID,
		"customer_id":      tx.CustomerID,
		"transaction_type": tx.TransactionType,
		"reference_type":   tx.ReferenceType,
		"reference_id":     tx.ReferenceID,
		"payment_method":   tx.PaymentMethod,
		"performed_by":     tx.PerformedBy,
		"amount":           tx.Amount,
		"balance_after":    tx.BalanceAfter,
		"notes":            tx.Notes,
		"created_at":       tx.CreatedAt,
		"updated_at":       tx.UpdatedAt,
	}
	if _, err := createRecord(ctx, repo, "CustomerTransaction", txMap); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.customer_transaction.create_failed",
			"sales.service",
			"customer_charge",
			err,
		)
	}
	return nil
}
