package service

import (
	"context"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// minPriceGuardLogicKey is the configurable minimum-price rule: given the
// product, its own min_price and the price asked, it may name the floor
// (min_price or floor_price output).
const minPriceGuardLogicKey = "pricing.min_price_guard"

// minPriceFloor is the lowest net unit price a sale may take the product to
// without approval: the floor the published pricing.min_price_guard rule
// names, else the product's own min_price (fieldMin). 0 means no floor.
// Every minimum-price check goes through it: POS sales
// (saleLinesBelowMinPrice), sales order confirmation
// (salesOrderLinesBelowMinPrice) and price resolution (applyMinPriceGuard).
//
// One request asks the same question more than once: a sale prices each line
// (applyMinPriceGuard) and then checks the booked line (saleLinesBelowMinPrice),
// and an undiscounted line of a product with no minimum of its own gives the
// rule the same input both times. The answer for an exact input is kept on the
// request's pricing cache, so the rule runs once for it. The check on the
// booked price is never skipped: a discounted line is a different input and
// is evaluated on its own.
func minPriceFloor(ctx context.Context, productID string, fieldMin, unitPrice, quantity float64) float64 {
	cache, _ := ctx.Value(pricingRequestCacheKey{}).(*pricingRequestCache)
	in := minPriceFloorInput{productID: productID, fieldMin: fieldMin, unitPrice: unitPrice, quantity: quantity}
	if floor, ok := cache.minPriceFloor(in); ok {
		return floor
	}
	floor := evaluateMinPriceFloor(ctx, productID, fieldMin, unitPrice, quantity)
	cache.storeMinPriceFloor(in, floor)
	return floor
}

func evaluateMinPriceFloor(ctx context.Context, productID string, fieldMin, unitPrice, quantity float64) float64 {
	result, ok := logicinvoke.EvaluateExtended(ctx, minPriceGuardLogicKey, map[string]any{
		"product_id":  productID,
		"min_price":   fieldMin,
		"final_price": unitPrice,
		"quantity":    quantity,
	})
	if ok {
		if floor, ok := logicinvoke.FloatOutput(result, "min_price", "floor_price"); ok && floor > 0 {
			return floor
		}
	}
	return fieldMin
}

// applyMinPriceGuard raises a price the pricing.resolve rules produced to the
// product's floor (the pricing.min_price_guard rule, else fieldMin, the
// product's own min_price), as the built-in engine does: a product whose
// catalog price is already under its minimum is left as it is.
func applyMinPriceGuard(ctx context.Context, out *types.ResolvePriceResponse, req types.ResolvePriceRequest, fieldMin float64) {
	if out == nil {
		return
	}
	floor := minPriceFloor(ctx, req.ProductID, fieldMin, out.FinalPrice.InexactFloat64(), out.Quantity)
	if floor <= 0 {
		return
	}
	minPrice := decimal.NewFromFloat(floor)
	if out.BasePrice.IsPositive() && minPrice.GreaterThan(out.BasePrice) {
		return
	}
	if out.FinalPrice.LessThan(minPrice) {
		out.FinalPrice = minPrice
		if out.Quantity > 0 {
			out.LineTotal = minPrice.Mul(decimal.NewFromFloat(out.Quantity))
		}
	}
}
