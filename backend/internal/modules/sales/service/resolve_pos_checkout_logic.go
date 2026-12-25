package service

import (
	"context"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const posCheckoutValidateLogicKey = "pos.checkout.validate"

type posCheckoutValidateResult struct {
	Valid           bool
	RejectionReason string
	UsedLogic       bool
}

func evaluatePOSCheckoutValidate(ctx context.Context, p saleParams) posCheckoutValidateResult {
	return evaluatePOSCheckoutValidateInput(
		ctx,
		countSaleItems(p),
		checkoutDueByPaymentMethod(p),
		p.PaymentMethod,
		checkoutAmountReceived(p),
		p.CustomerID,
	)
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
) posCheckoutValidateResult {
	if !sale.IsCashMethod(paymentMethod) {
		amountReceived = cartTotal
	}

	r := logicinvoke.Resolve(ctx, posCheckoutValidateLogicKey, map[string]any{
		"item_count":      itemCount,
		"cart_total":      cartTotal,
		"payment_method":  paymentMethod,
		"amount_received": amountReceived,
		"customer_id":     customerID,
		"channel":         "pos",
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

// EvaluatePOSCheckoutValidate runs pos.checkout.validate when published for the tenant.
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
	return evaluatePOSCheckoutValidateInput(ctx, itemCount, cartTotal, paymentMethod, amountReceived, customerID)
}
