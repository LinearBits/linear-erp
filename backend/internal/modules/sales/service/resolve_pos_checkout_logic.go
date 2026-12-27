package service

import (
	"context"
	"slices"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const posCheckoutValidateLogicKey = "pos.checkout.validate"

type posCheckoutValidateResult struct {
	Valid           bool
	RejectionReason string
	UsedLogic       bool
}

func evaluatePOSCheckoutValidate(ctx context.Context, p saleParams, payments plugincaps.CheckoutPayments) posCheckoutValidateResult {
	return evaluatePOSCheckoutValidateInput(
		ctx,
		countSaleItems(p),
		checkoutDueByPaymentMethod(p),
		p.PaymentMethod,
		checkoutAmountReceived(p),
		p.CustomerID,
		payments,
	)
}

// Where a sale checked out at a till was ordered, as the channel input of the
// rules names it. An order of the order desk is paid by deposits and invoices
// and never comes through checkout.
const (
	checkoutChannelTill   = "pos"
	checkoutChannelOnline = "web"
)

func saleChannel(p saleParams) string {
	if p.OnlineOrderID != "" {
		return checkoutChannelOnline
	}
	return checkoutChannelTill
}

// checkoutPayments tells the checkout rule where the sale was ordered and what
// each payment method pays. Payments that do not add up are left out:
// resolveSaleTendersChecked refuses them after the rule.
func checkoutPayments(p saleParams, loyaltyRate float64) plugincaps.CheckoutPayments {
	out := plugincaps.CheckoutPayments{Channel: saleChannel(p)}
	if paid, err := resolveSaleTenders(p, loyaltyRate); err == nil {
		out.Amounts = make(map[string]float64, len(paid.Tenders))
		for _, t := range paid.Tenders {
			out.Amounts[t.Method] = t.Amount.InexactFloat64()
		}
	}
	return out
}

// checkoutPaymentInputs lists the payment methods in use and what every method
// pays, 0 for one not used, so a rule may compare any of them.
func checkoutPaymentInputs(paid map[string]float64, method string, total float64) ([]string, map[string]any) {
	if len(paid) == 0 && method != tenderMethodSplit {
		paid = map[string]float64{method: total}
	}
	amounts := make(map[string]any, len(checkoutTenderMethods))
	for known := range checkoutTenderMethods {
		amounts[known] = 0.0
	}
	methods := []string{}
	for used, amount := range paid {
		if used != "" && amount > 0 {
			amounts[used] = amount
			methods = append(methods, used)
		}
	}
	slices.Sort(methods)
	return methods, amounts
}

// checkoutDueByPaymentMethod is the part of the total the payment method must
// cover: gift-card redemptions and redeemed loyalty points are tenders that
// settle the rest (the terminal checks the same amount before it submits).
// resolveSaleTenders verifies those tenders afterwards.
func checkoutDueByPaymentMethod(p saleParams) float64 {
	due := p.Total
	details, err := parseSaleTenderEffectDetails(p.PaymentDetails)
	if err != nil {
		return due.InexactFloat64()
	}
	if charges, err := saleGiftCardCharges(details, int32(money.Decimals(p.Currency))); err == nil {
		for _, c := range charges {
			due = due.Sub(c.amount)
		}
	}
	if details.Loyalty.PointsRedeemed > 0 && details.Loyalty.Discount > 0 {
		due = due.Sub(decimal.NewFromFloat(details.Loyalty.Discount))
	}
	for _, t := range p.Tenders {
		if (t.Method == tenderMethodStoreCredit || t.Method == exchangeCreditTender || t.Method == prepaidOrderTender) && t.Amount.IsPositive() {
			due = due.Sub(t.Amount)
		}
	}
	if due.IsNegative() {
		return 0
	}
	return due.InexactFloat64()
}

func countSaleItems(p saleParams) int {
	itemCount := 0
	for _, item := range p.Items {
		if item.ProductID != "" && item.Quantity > 0 {
			itemCount++
		}
	}
	return itemCount
}

func checkoutAmountReceived(p saleParams) float64 {
	if sale.IsCashMethod(p.PaymentMethod) {
		return p.AmountReceived.InexactFloat64()
	}
	return p.Total.InexactFloat64()
}

func evaluatePOSCheckoutValidateInput(
	ctx context.Context,
	itemCount int,
	cartTotal float64,
	paymentMethod string,
	amountReceived float64,
	customerID string,
	payments plugincaps.CheckoutPayments,
) posCheckoutValidateResult {
	if !sale.IsCashMethod(paymentMethod) {
		amountReceived = cartTotal
	}
	channel := checkoutChannelTill
	if payments.Channel == checkoutChannelOnline {
		channel = checkoutChannelOnline
	}
	methods, amounts := checkoutPaymentInputs(payments.Amounts, paymentMethod, cartTotal)

	r := logicinvoke.Resolve(ctx, posCheckoutValidateLogicKey, map[string]any{
		"item_count":      itemCount,
		"cart_total":      cartTotal,
		"payment_method":  paymentMethod,
		"payment_methods": methods,
		"payment_amounts": amounts,
		"amount_received": amountReceived,
		"customer_id":     customerID,
		"channel":         channel,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return posCheckoutValidateResult{Valid: true}
	}
	if r.Error != "" || len(r.Output) == 0 {
		// Logic engine was configured but errored — reject the checkout so the
		// cashier is aware the validation step did not execute correctly.
		return posCheckoutValidateResult{Valid: false, RejectionReason: "checkout validation unavailable"}
	}

	out := posCheckoutValidateResult{Valid: true, UsedLogic: true}
	if v, ok := r.Output["valid"].(bool); ok {
		out.Valid = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

// EvaluatePOSCheckoutValidate runs pos.checkout.validate when published for the
// tenant, with the payments plugincaps.WithCheckoutPayments attached.
func EvaluatePOSCheckoutValidate(
	ctx context.Context,
	itemCount int,
	cartTotal float64,
	paymentMethod string,
	amountReceived float64,
	customerID string,
) posCheckoutValidateResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePOSCheckoutValidate")
	defer span.End()
	return evaluatePOSCheckoutValidateInput(ctx, itemCount, cartTotal, paymentMethod, amountReceived, customerID,
		plugincaps.CheckoutPaymentsFromContext(ctx))
}
