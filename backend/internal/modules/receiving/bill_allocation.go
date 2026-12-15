package receiving

import (
	"context"
	"math"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type receiptBillHistory struct {
	Quantity, Amount float64
}

type billAllocation struct {
	quantity int64
	amount   decimal.Decimal
}

func (r *receiver) allocatePurchaseBillAmounts(ctx context.Context, scope receiptScope, orderID string, lines []receiptLine, orderLines []orderLine, decimals int) error {
	var history map[string]receiptBillHistory
	for _, line := range orderLines {
		if line.Received > 0 {
			var err error
			history, err = r.receipts.PurchaseBillHistory(ctx, scope, orderID, decimals)
			if err != nil {
				return err
			}
			break
		}
	}
	return applyPurchaseBillAmounts(lines, orderLines, history, decimals)
}

func applyPurchaseBillAmounts(lines []receiptLine, orderLines []orderLine, history map[string]receiptBillHistory, decimals int) error {
	byID := make(map[string]orderLine, len(orderLines))
	for _, line := range orderLines {
		byID[line.ID] = line
	}
	allocated := make(map[string]billAllocation)
	for i := range lines {
		line := &lines[i]
		id := line.PurchaseOrderLineID
		order := byID[id]
		ordered := money.ToMinor(order.Ordered, money.MaxDecimals)
		unitPrice := max(order.BillUnitPrice, order.UnitCost)
		if ordered <= 0 || !(unitPrice >= 0) || math.IsInf(unitPrice, 0) {
			return apperr.Conflict("purchase order line has invalid billing terms")
		}
		orderAmount := decimal.NewFromFloat(unitPrice).Mul(decimal.NewFromInt(ordered)).Shift(int32(decimals - money.MaxDecimals)).Round(0)
		share := func(quantity int64) decimal.Decimal {
			return orderAmount.Mul(decimal.NewFromInt(quantity)).DivRound(decimal.NewFromInt(ordered), 0)
		}
		previous, exists := allocated[id]
		if !exists {
			previous.quantity = money.ToMinor(order.Received, money.MaxDecimals)
			previous.amount = share(previous.quantity)
			if prior, ok := history[id]; ok && money.ToMinor(prior.Quantity, money.MaxDecimals) == previous.quantity {
				previous.amount = decimal.NewFromFloat(prior.Amount).Shift(int32(decimals)).Round(0)
			}
		}
		quantity := previous.quantity + money.ToMinor(line.Quantity, money.MaxDecimals)
		// Difference between cumulative amounts carries prior rounding forward without changing posted bills.
		total := decimal.Max(previous.amount, share(quantity))
		amount := money.FromDecimal(total.Sub(previous.amount).Shift(-int32(decimals)), decimals)
		line.BillAmount = &amount
		allocated[id] = billAllocation{quantity, total}
	}
	return nil
}
