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
// discounts are kept when they are consistent (each within its own line,
// together not above the order discount); the rest of the order discount (the
// cart-level part) is spread in proportion to each line's remaining net, by
// largest remainder with ties to the earlier line. The result always sums to
// the order discount (capped at the subtotal) and no line goes below zero.
// The POS computes the same split (posCartTotals.ts allocateLineDiscounts).
func allocateSaleLineDiscounts(gross, clientLine []float64, orderDiscount float64, decimals int) []float64 {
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

	weights := make([]float64, n)
	for i := range weights {
		weights[i] = float64(grossM[i] - lineM[i])
	}
	shares := money.Allocate(orderM-sumLine, weights)
	out := make([]float64, n)
	for i := range out {
		out[i] = money.FromMinor(lineM[i]+shares[i], decimals)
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
