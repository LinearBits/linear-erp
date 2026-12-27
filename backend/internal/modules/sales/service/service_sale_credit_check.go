package service

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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

// validateSaleAccountCredit checks what a sale puts on the customer's account,
// and notes on it when the company's own rule let it through.
func (s *DefaultService) validateSaleAccountCredit(ctx context.Context, p saleParams) (saleParams, error) {
	p.CreditRuledAt = nil
	chargeAmount := accountCreditChargeAmount(p)
	if chargeAmount <= 0 {
		return p, nil
	}
	if p.CustomerID == "" {
		return p, apperr.Validation("customer_id is required for account credit sales")
	}

	cust, err := s.customerLookup.GetCustomer(ctx, p.CustomerID)
	if err != nil {
		return p, err
	}
	if cust == nil {
		return p, apperr.Validation("customer not found for account credit sale")
	}
	if !cust.AllowCredit {
		return p, apperr.Validation("This customer cannot buy on account.")
	}
	ruled, err := s.checkAccountCredit(ctx, p, cust, chargeAmount, cust.CreditUsed)
	if ruled && err == nil {
		p.CreditRuledAt = &cust.CreditUsed
	}
	return p, err
}

// checkAccountCredit decides whether a customer who owes openBalance may charge
// chargeAmount to their account: by the company's own rule (ruled), which may
// go past the limit and may allow a customer without one, else by the limit.
func (s *DefaultService) checkAccountCredit(ctx context.Context, p saleParams, cust *plugincaps.CustomerInfo, chargeAmount, openBalance float64) (ruled bool, err error) {
	refusal, ruled, err := s.askOwnCreditRule(ctx, creditQuestion{
		customer: cust, companyID: p.CompanyID, amount: chargeAmount, owes: openBalance, decimals: money.Decimals(p.Currency),
	})
	if err != nil {
		return ruled, err
	}
	if ruled {
		if refusal == "" {
			return true, nil
		}
		return true, logicinvoke.Refused(ctx, salesCreditCheckLogicKey, apperr.Validation("Account credit declined: "+refusal))
	}
	creditLimit := cust.CreditLimit
	if creditLimit <= 0 {
		return false, apperr.Validation("This customer has no credit limit set, so they cannot buy on account.")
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
		return false, apperr.Validation(fmt.Sprintf("Account credit declined: %s", reason))
	}
	return false, nil
}

// recheckAccountCredit asks the company's own rule again when what the customer
// owes changed since it let the charge through (another till, a payment). The
// customer's row is locked once the charge is on their balance, so no other
// sale changes it after this.
func (s *DefaultService) recheckAccountCredit(ctx context.Context, p saleParams, balance float64) error {
	if p.CreditRuledAt == nil {
		return nil
	}
	charge := p.AmountToAcct.InexactFloat64()
	owed := balance - charge
	if saleMinor(p, owed) == saleMinor(p, *p.CreditRuledAt) {
		return nil
	}
	cust, err := s.customerLookup.GetCustomer(ctx, p.CustomerID)
	if err != nil {
		return err
	}
	_, err = s.checkAccountCredit(ctx, p, cust, charge, owed)
	return err
}
