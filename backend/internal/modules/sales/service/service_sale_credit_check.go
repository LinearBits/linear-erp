package service

import (
	"github.com/shopspring/decimal"

	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func accountCreditChargeAmount(p saleParams) float64 {
	if p.AmountToAcct.GreaterThan(decimal.NewFromFloat(0)) {
		return p.AmountToAcct.InexactFloat64()
	}
	if tender.IsAccount(p.PaymentMethod) {
		return p.Total.InexactFloat64()
	}
	return 0
}

func (s *DefaultService) validateSaleAccountCredit(ctx context.Context, p saleParams) error {
	chargeAmount := accountCreditChargeAmount(p)
	if chargeAmount <= 0 {
		return nil
	}
	if p.CustomerID == "" {
		return apperr.Validation("customer_id is required for account credit sales")
	}

	cust, err := s.customerLookup.GetCustomer(ctx, p.CustomerID)
	if err != nil {
		return err
	}
	if cust == nil {
		return apperr.Validation("customer not found for account credit sale")
	}
	if !cust.AllowCredit {
		return apperr.Validation("This customer cannot buy on account.")
	}

	openBalance := cust.CreditUsed
	creditLimit := cust.CreditLimit
	if creditLimit <= 0 {
		return apperr.Validation("This customer has no credit limit set, so they cannot buy on account.")
	}

	check := evaluateSalesCreditCheck(
		ctx,
		p.CustomerID,
		chargeAmount,
		creditLimit,
		openBalance,
		customerCreditRiskTier(cust.CustomerType, openBalance, creditLimit),
	)
	if !check.Approved {
		reason := check.RejectionReason
		if reason == "" {
			reason = "not approved"
		}
		return apperr.Validation(fmt.Sprintf("Account credit declined: %s", reason))
	}
	return nil
}
