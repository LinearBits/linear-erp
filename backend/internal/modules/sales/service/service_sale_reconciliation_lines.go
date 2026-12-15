package service

import (
	"math"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// allocateSaleLineDiscounts splits the order discount across sale lines, in
// minor units of a currency with the given decimals. Client per-line
// discounts (the cashier's own) are kept when they are consistent (each within
// its own line, together not above the order discount). Each line then
// carries the verified promotions the server placed on it (promoLine), as far
// as the line and the rest of the order discount reach, scaled down in
// proportion when the order discount does not cover them all. What is left
// (a coupon, a cart discount, a promotion that did not fit its lines) is
// spread in proportion to each line's remaining net, by largest remainder
// with ties to the earlier line. The result always sums to the order discount
// (capped at the subtotal) and no line goes below zero. The POS computes the
// same split (cart.ts cartTotals).
func allocateSaleLineDiscounts(gross, clientLine, promoLine []float64, orderDiscount float64, decimals int) []float64 {
	n := len(gross)
	grossM := make([]int64, n)
	var totalGross int64
	for i, g := range gross {
		grossM[i] = money.ToMinor(math.Max(0, g), decimals)
		totalGross += grossM[i]
	}
	orderM := min(money.ToMinor(math.Max(0, orderDiscount), decimals), totalGross)

	lineM := make([]int64, n)
	var sumLine int64
	for i := 0; i < n && i < len(clientLine); i++ {
		c := min(max(money.ToMinor(clientLine[i], decimals), 0), grossM[i])
		lineM[i] = c
		sumLine += c
	}
	if sumLine > orderM {
		lineM = make([]int64, n)
		sumLine = 0
	}

	promoM := make([]int64, n)
	var sumPromo int64
	for i := 0; i < n && i < len(promoLine); i++ {
		promoM[i] = min(max(money.ToMinor(promoLine[i], decimals), 0), grossM[i]-lineM[i])
		sumPromo += promoM[i]
	}
	if budget := orderM - sumLine; sumPromo > budget {
		weights := make([]float64, n)
		for i := range weights {
			weights[i] = float64(promoM[i])
		}
		promoM = money.Allocate(budget, weights)
		sumPromo = budget
	}

	weights := make([]float64, n)
	for i := range weights {
		weights[i] = float64(grossM[i] - lineM[i] - promoM[i])
	}
	shares := money.Allocate(orderM-sumLine-sumPromo, weights)
	out := make([]float64, n)
	for i := range out {
		out[i] = money.FromMinor(lineM[i]+promoM[i]+shares[i], decimals)
	}
	return out
}

// saleLineRuleTaxes splits a line's booked tax over the rules that levied it.
func saleLineRuleTaxes(t plugincaps.LineTax, lineTax float64, decimals int) []types.SaleLineTax {
	rules := docpricing.RuleTaxes(t, lineTax, decimals)
	if rules == nil {
		return nil
	}
	out := make([]types.SaleLineTax, len(rules))
	for i, r := range rules {
		out[i] = types.SaleLineTax{RuleID: r.RuleID, Name: r.Name, Rate: r.Rate, Amount: r.Amount}
	}
	return out
}
