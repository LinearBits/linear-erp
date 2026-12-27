package service

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// minPriceGuardLogicKey is the configurable minimum-price rule: given the
// product, its own min_price and the price asked, it says whether that price
// is allowed and may name the floor (floor_price or min_price output).
const minPriceGuardLogicKey = "pricing.min_price_guard"

// belowMinPriceCode is the platform table's word for a price under the
// product's minimum. The checks have their own sentence for it.
const belowMinPriceCode = "below_min_price"

// minPriceVerdict is what the minimum-price check says about one unit price.
type minPriceVerdict struct {
	// floor is the lowest net unit price that needs no approval; 0 means none.
	floor float64
	// own is set when a rule the company published answered. It counts for
	// administrators too, whom no other limit holds.
	own bool
	// refused is that rule not allowing the price asked, whatever the floor,
	// and reason is why, in its own words.
	refused bool
	reason  string
}

// breached reports whether a line that brings in net for quantity units needs
// approval; minor puts money in the currency's minor units.
func (v minPriceVerdict) breached(net, quantity float64, minor func(float64) int64) bool {
	return v.refused || v.floor > 0 && minor(net) < minor(v.floor*quantity)
}

// minPriceBreach is a line below its floor, or at a price the company's own
// rule does not allow (then with the reason the rule gives, if any).
type minPriceBreach struct {
	product string
	reason  string
	own     bool
}

// ownMinPriceBreaches are the breaches of a rule the company published.
func ownMinPriceBreaches(breaches []minPriceBreach) []minPriceBreach {
	var own []minPriceBreach
	for _, b := range breaches {
		if b.own {
			own = append(own, b)
		}
	}
	return own
}

// minPriceBreachTexts says which products are below their minimum price (their
// names, then below) and why the company's rule does not allow the others.
func minPriceBreachTexts(breaches []minPriceBreach, below string) []string {
	var names, refused []string
	for _, b := range breaches {
		if b.reason == "" {
			names = append(names, b.product)
		} else {
			refused = append(refused, b.product+": "+b.reason)
		}
	}
	if len(names) == 0 {
		return refused
	}
	return append([]string{strings.Join(names, ", ") + " " + below}, refused...)
}

// minPriceFloor is the lowest net unit price a sale may take the product to
// without approval: the floor of its minPriceCheck. 0 means no floor.
func minPriceFloor(ctx context.Context, productID string, fieldMin, unitPrice, quantity float64) float64 {
	return minPriceCheck(ctx, productID, fieldMin, unitPrice, quantity).floor
}

// minPriceCheck judges a net unit price: by the published
// pricing.min_price_guard rule, else by the product's own min_price
// (fieldMin). Every minimum-price check goes through it: POS sales
// (saleLinesBelowMinPrice), sales order confirmation, quotations and layaways
// (salesDocumentLinesBelowMinPrice) and price resolution (applyMinPriceGuard).
//
// One request asks the same question more than once: a sale prices each line
// (applyMinPriceGuard) and then checks the booked line (saleLinesBelowMinPrice),
// and an undiscounted line of a product with no minimum of its own gives the
// rule the same input both times. The answer for an exact input is kept on the
// request's pricing cache, so the rule runs once for it. The check on the
// booked price is never skipped: a discounted line is a different input and
// is evaluated on its own.
func minPriceCheck(ctx context.Context, productID string, fieldMin, unitPrice, quantity float64) minPriceVerdict {
	cache, _ := ctx.Value(pricingRequestCacheKey{}).(*pricingRequestCache)
	in := minPriceCheckInput{productID: productID, fieldMin: fieldMin, unitPrice: unitPrice, quantity: quantity}
	if verdict, ok := cache.minPriceVerdict(in); ok {
		return verdict
	}
	verdict := evaluateMinPrice(ctx, in)
	cache.storeMinPriceVerdict(in, verdict)
	return verdict
}

func evaluateMinPrice(ctx context.Context, in minPriceCheckInput) minPriceVerdict {
	verdict := minPriceVerdict{floor: in.fieldMin}
	r, ok := logicinvoke.ResolveOptional(ctx, minPriceGuardLogicKey, map[string]any{
		"product_id":  in.productID,
		"min_price":   in.fieldMin,
		"final_price": in.unitPrice,
		"quantity":    in.quantity,
	})
	if !ok || r.Error != "" || len(r.Output) == 0 {
		return verdict
	}
	floor, named := logicinvoke.FloatOutput(r.Output, "floor_price")
	if !named || floor <= 0 {
		// The rule's graph hands its input through, so min_price is the rule's own
		// answer only when it is not the product's minimum it was given.
		floor, named = logicinvoke.FloatOutput(r.Output, "min_price")
		named = named && floor > 0 && floor != in.fieldMin
	}
	if named {
		verdict.floor = floor
	}
	allowed, answered := logicinvoke.BoolOutput(r.Output, "allowed")
	if !r.Source.Own() || !answered {
		return verdict
	}
	verdict.own = true
	verdict.refused = !allowed
	if allowed && !named {
		// The company's rule allows this price without naming a floor, so the
		// product's own minimum does not hold it either.
		verdict.floor = 0
	}
	if reason := trimLogicString(r.Output["reason"]); reason != belowMinPriceCode {
		verdict.reason = ruleWords(reason)
	}
	return verdict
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
