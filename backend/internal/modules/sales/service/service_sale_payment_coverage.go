package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/loyaltyprogram"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// defaultLoyaltyRedemptionRate matches ValidateLoyaltyRedemption's fallback.
const defaultLoyaltyRedemptionRate = loyaltyprogram.DefaultRedemptionRate

// Tender methods recorded for value applied from gift cards / loyalty points.
const (
	tenderMethodGiftCard      = "gift_card"
	tenderMethodLoyaltyPoints = "loyalty_points"
	tenderMethodAccountCredit = "account_credit"
	tenderMethodStoreCredit   = "store_credit"
)

// loyaltyCoverageValue values redeemed points at the server-side rate; points
// are worth nothing without an active program that values them.
func loyaltyCoverageValue(pointsRedeemed, redemptionRate float64) float64 {
	if pointsRedeemed <= 0 || redemptionRate <= 0 {
		return 0
	}
	return pointsRedeemed * redemptionRate
}

// saleLoyaltyRedemptionRate returns the redemption rate checkout values the
// sale's points at: the same deterministic program choice as the redemption
// preview and ValidateLoyaltyRedemption (companyRedemptionRate), or the default
// when the sale redeems no points.
func saleLoyaltyRedemptionRate(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) (float64, error) {
	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return 0, err
	}
	if details.Loyalty.PointsRedeemed <= 0 {
		return defaultLoyaltyRedemptionRate, nil
	}
	return companyRedemptionRate(ctx, repo, p.TenantID, p.CompanyID)
}

// tenderMethodSplit is the sale payment method of a sale paid by several
// tenders (split_payments).
const tenderMethodSplit = "split"

// checkoutTenderMethods are the tenders a sale can be paid with.
var checkoutTenderMethods = map[string]bool{
	"cash": true, "card": true, "mobile_payment": true, "bank_transfer": true,
	tenderMethodCheck: true, tenderMethodAccountCredit: true, tenderMethodStoreCredit: true,
	tenderMethodGiftCard: true, tenderMethodLoyaltyPoints: true, exchangeCreditTender: true,
	prepaidOrderTender: true,
}

// checkoutTenderMethod accepts a known tender and refuses anything else: an
// unknown method would book goods paid for with nothing.
func checkoutTenderMethod(m string) (string, error) {
	if !checkoutTenderMethods[m] {
		return "", apperr.Validation(fmt.Sprintf("unknown payment method %q", m))
	}
	return m, nil
}

func isGiftCardTenderMethod(m string) bool {
	return tender.Classify(m) == tender.GiftCard
}

func isLoyaltyTenderMethod(m string) bool {
	return tender.Classify(m) == tender.Loyalty
}

func addTender(lines []sale.Tender, method string, amount decimal.Decimal) []sale.Tender {
	if !amount.IsPositive() {
		return lines
	}
	for i := range lines {
		if lines[i].Method == method {
			lines[i].Amount = lines[i].Amount.Add(amount)
			return lines
		}
	}
	return append(lines, sale.Tender{Method: method, Amount: amount})
}

type checkoutSplit struct {
	method string
	amount decimal.Decimal
}

func parseCheckoutSplits(details saleTenderEffectDetails, decimals int32, giftCards, loyalty decimal.Decimal, paymentMethod string) ([]checkoutSplit, error) {
	var splits []checkoutSplit
	declaredGiftCards, declaredLoyalty := decimal.Zero, decimal.Zero
	for _, sp := range details.Splits {
		method, err := checkoutTenderMethod(sp.Method)
		if err != nil {
			return nil, err
		}
		if sp.Amount <= 0 {
			return nil, apperr.Validation("split payment amount must be positive")
		}
		amount := decimal.NewFromFloat(sp.Amount).Round(decimals)
		if !amount.IsPositive() {
			return nil, apperr.Validation("split payment amount must be positive after rounding")
		}
		if isGiftCardTenderMethod(method) {
			declaredGiftCards = declaredGiftCards.Add(amount)
			continue
		}
		if isLoyaltyTenderMethod(method) {
			declaredLoyalty = declaredLoyalty.Add(amount)
			continue
		}
		if paymentMethod != tenderMethodSplit && method != paymentMethod {
			return nil, apperr.Validation("payment method does not match split_payments")
		}
		splits = append(splits, checkoutSplit{method: method, amount: amount})
	}
	if declaredGiftCards.IsPositive() && !declaredGiftCards.Equal(giftCards) {
		return nil, apperr.Validation("gift card split amount does not match gift card redemptions")
	}
	if declaredLoyalty.IsPositive() && !declaredLoyalty.Equal(loyalty) {
		return nil, apperr.Validation("loyalty split amount does not match redeemed points value")
	}
	return splits, nil
}

// resolveSaleTenders is the server-side authority for how a sale is paid. The
// amount due is Total (already reconciled against the catalog) plus
// TipAmount. Every amount is in minor units of the sale currency and must
// cover exactly: nothing short of the amount due is absorbed. Gift-card redemptions and loyalty points (valued at
// points × the program's redemption rate, never the client's currency value)
// settle part of it; the rest must be covered by the payment method (single
// tender) or by split_payments. It rejects under-payment, non-cash
// over-payment, an amount_to_account that disagrees with the tenders, and it
// recomputes change_given (only cash gives change).
//
// On success p.Tenders holds one line per tender method, net of change, summing
// to Total+TipAmount; CashNet/CardNet are the drawer-cash and card parts; and
// AmountReceived/AmountToAcct/ChangeGiven are replaced by the server values.
// A zero-value sale has no tenders.
func resolveSaleTenders(p saleParams, loyaltyRate float64) (saleParams, error) {
	if p.TipAmount.IsNegative() {
		return p, apperr.Validation("tip_amount cannot be negative")
	}
	if p.PaymentMethod != tenderMethodSplit {
		if _, err := checkoutTenderMethod(p.PaymentMethod); err != nil {
			return p, err
		}
	}
	d := int32(money.Decimals(p.Currency))
	if !p.TipAmount.Equal(p.TipAmount.Round(d)) {
		return p, apperr.Validation("tip_amount must use whole currency minor units")
	}
	due := p.Total.Add(p.TipAmount).Round(d)
	if !due.IsPositive() {
		p.Tenders = []sale.Tender{}
		p.CashNet, p.CardNet = decimal.Zero, decimal.Zero
		p.AmountReceived, p.AmountToAcct, p.ChangeGiven = decimal.Zero, decimal.Zero, decimal.Zero
		return p, nil
	}

	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return p, apperr.BadRequest("invalid payment details")
	}

	charges, err := saleGiftCardCharges(details, d)
	if err != nil {
		return p, err
	}
	giftCards := decimal.Zero
	for _, c := range charges {
		giftCards = giftCards.Add(c.amount)
	}
	if giftCards.GreaterThan(due) {
		return p, apperr.Validation(fmt.Sprintf(
			"gift card redemptions (%s) exceed the amount due (%s)", giftCards.StringFixed(d), due.StringFixed(d),
		))
	}
	hasCustomer := strings.TrimSpace(p.CustomerID) != ""
	loyalty := decimal.Zero
	if details.Loyalty.PointsRedeemed > 0 {
		if !hasCustomer {
			return p, apperr.Validation("loyalty points redemption requires a customer")
		}
		if loyaltyRate <= 0 {
			return p, apperr.Validation("loyalty points cannot be redeemed: the company has no active loyalty program that gives points a value")
		}
		loyalty = decimal.NewFromFloat(loyaltyCoverageValue(details.Loyalty.PointsRedeemed, loyaltyRate)).Round(d)
		// Points are a tender, never a discount: a client that values them
		// higher than the program did its own sums with a figure the server
		// does not honour (e.g. folded the points into the discount as well).
		if declared := decimal.NewFromFloat(details.Loyalty.Discount).Round(d); declared.GreaterThan(loyalty) {
			return p, apperr.Validation(fmt.Sprintf(
				"%s loyalty points are worth %s at the program rate, not %s",
				decimal.NewFromFloat(details.Loyalty.PointsRedeemed).String(), loyalty.StringFixed(d), declared.StringFixed(d),
			))
		}
		// Every redeemed point is spent, so points worth more than what is
		// left to pay would be consumed for nothing.
		room := due.Sub(giftCards)
		if loyalty.GreaterThan(room) {
			return p, apperr.Validation(fmt.Sprintf(
				"loyalty points worth %s exceed the %s left to pay after gift cards; redeem fewer points",
				loyalty.StringFixed(d), room.StringFixed(d),
			))
		}
	}
	remaining := due.Sub(giftCards).Sub(loyalty)

	splits, err := parseCheckoutSplits(details, d, giftCards, loyalty, p.PaymentMethod)
	if err != nil {
		return p, err
	}
	method := p.PaymentMethod
	multi := len(splits) >= 2 || method == tenderMethodSplit

	var lines []sale.Tender
	cashNet, cardNet, account, change := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	received, toAccount := p.AmountReceived.Round(d), p.AmountToAcct.Round(d)

	if !multi {
		if len(splits) == 1 {
			method = splits[0].method
			declared := splits[0].amount
			if sale.IsCashMethod(method) {
				if received.IsPositive() && !received.Equal(declared) {
					return p, apperr.Validation("single cash split amount must match amount_received")
				}
				received = declared
			} else if !declared.Equal(remaining) {
				return p, apperr.Validation(fmt.Sprintf(
					"single split amount (%s) must equal the amount due (%s)", declared.StringFixed(d), remaining.StringFixed(d),
				))
			}
		}
		switch {
		case !remaining.IsPositive():
			remaining = decimal.Zero
			if sale.IsCashMethod(method) && received.IsPositive() {
				change = received
			}
		case isGiftCardTenderMethod(method) || isLoyaltyTenderMethod(method):
			return p, apperr.Validation(fmt.Sprintf(
				"gift card and loyalty redemptions leave %s unpaid", remaining.StringFixed(d),
			))
		case sale.IsCashMethod(method):
			if !received.IsPositive() {
				received = remaining
			}
			if received.LessThan(remaining) {
				return p, apperr.Validation(fmt.Sprintf(
					"cash received (%s) is less than the amount due (%s)", received.StringFixed(d), remaining.StringFixed(d),
				))
			}
			if received.GreaterThan(remaining) {
				change = received.Sub(remaining)
			}
			cashNet = remaining
		case method == tenderMethodAccountCredit:
			if toAccount.IsPositive() && !toAccount.Equal(remaining) {
				return p, apperr.Validation(fmt.Sprintf(
					"amount_to_account (%s) must equal the amount due (%s)", toAccount.StringFixed(d), remaining.StringFixed(d),
				))
			}
			account = remaining
		default:
			if toAccount.IsPositive() {
				return p, apperr.Validation("amount_to_account requires account_credit, partial_cash or split payment")
			}
			if sale.IsCardMethod(method) {
				cardNet = remaining
			}
		}
		lines = addTender(lines, method, remaining)
	} else {
		if len(splits) == 0 && remaining.IsPositive() {
			return p, apperr.Validation("split payment requires split_payments")
		}
		cashSum, nonCash := decimal.Zero, decimal.Zero
		for _, sp := range splits {
			if sale.IsCashMethod(sp.method) {
				cashSum = cashSum.Add(sp.amount)
				continue
			}
			nonCash = nonCash.Add(sp.amount)
			if sp.method == tenderMethodAccountCredit {
				account = account.Add(sp.amount)
			}
			if sale.IsCardMethod(sp.method) {
				cardNet = cardNet.Add(sp.amount)
			}
		}
		tendered := cashSum.Add(nonCash)
		if !remaining.IsPositive() {
			remaining = decimal.Zero
			if cashSum.IsPositive() {
				change = cashSum
			}
		} else {
			if tendered.LessThan(remaining) {
				return p, apperr.Validation(fmt.Sprintf(
					"tendered amount (%s) is less than the amount due (%s)", tendered.StringFixed(d), remaining.StringFixed(d),
				))
			}
			if nonCash.GreaterThan(remaining) {
				return p, apperr.Validation(fmt.Sprintf(
					"non-cash tenders (%s) exceed the amount due (%s)", nonCash.StringFixed(d), remaining.StringFixed(d),
				))
			}
			if tendered.GreaterThan(remaining) {
				change = decimal.Min(tendered.Sub(remaining), cashSum)
			}
			if toAccount.IsPositive() && !toAccount.Equal(account) {
				return p, apperr.Validation(fmt.Sprintf(
					"amount_to_account (%s) does not match the account_credit split (%s)", toAccount.StringFixed(d), account.StringFixed(d),
				))
			}
			cashNet = cashSum.Sub(change)
		}
		cashLeft := cashNet
		for _, sp := range splits {
			if sale.IsCashMethod(sp.method) {
				take := decimal.Min(sp.amount, cashLeft)
				lines = addTender(lines, sp.method, take)
				cashLeft = cashLeft.Sub(take)
				continue
			}
			lines = addTender(lines, sp.method, sp.amount)
		}
	}
	// The invoice can carry at most the sale total, so tips need another tender.
	if account.GreaterThan(p.Total) {
		return p, apperr.Validation(fmt.Sprintf(
			"the account can be charged at most the sale total (%s); pay the tip another way", p.Total.StringFixed(d),
		))
	}

	lines = addTender(lines, tenderMethodGiftCard, giftCards)
	lines = addTender(lines, tenderMethodLoyaltyPoints, loyalty)
	if lines == nil {
		lines = []sale.Tender{}
	}
	// Tips are paid out to staff from the drawer in cash, so stored value
	// paying a tip would turn gift cards, points or credit into cash.
	if storedValue := storedValueTendered(lines); storedValue.GreaterThan(p.Total) {
		return p, apperr.Validation(fmt.Sprintf(
			"gift cards, loyalty points and store, exchange or account credit can pay at most the sale total (%s); pay the tip with cash or card",
			p.Total.StringFixed(d),
		))
	}

	if !hasCustomer {
		for _, t := range lines {
			if t.Method == tenderMethodStoreCredit || t.Method == tenderMethodAccountCredit {
				return p, apperr.Validation(t.Method + " payment requires a customer")
			}
		}
	}

	p.Tenders = lines
	p.CashNet = cashNet
	p.CardNet = cardNet
	p.AmountReceived = due.Add(change).Sub(account)
	p.AmountToAcct = account
	p.ChangeGiven = change
	return p, nil
}

// storedValueTendered sums the tenders drawn from value the business already
// holds for the customer rather than money handed over at the till.
func storedValueTendered(lines []sale.Tender) decimal.Decimal {
	total := decimal.Zero
	for _, t := range lines {
		switch t.Method {
		case tenderMethodGiftCard, tenderMethodLoyaltyPoints, tenderMethodStoreCredit,
			tenderMethodAccountCredit, exchangeCreditTender, prepaidOrderTender:
			total = total.Add(t.Amount)
		}
	}
	return total
}

// resolvedStoreCreditAmounts returns the store-credit tender amounts to debit.
func resolvedStoreCreditAmounts(p saleParams) []float64 {
	var out []float64
	for _, t := range p.Tenders {
		if t.Method == tenderMethodStoreCredit && t.Amount.IsPositive() {
			out = append(out, t.Amount.InexactFloat64())
		}
	}
	return out
}
