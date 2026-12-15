package domain

// ClampDiscount ensures a computed discount is non-negative, does not exceed
// the order/cart total, and respects an optional maxDiscount cap.
func ClampDiscount(discount, orderTotal, maxDiscount float64) float64 {
	if maxDiscount > 0 && discount > maxDiscount {
		discount = maxDiscount
	}
	if discount > orderTotal {
		discount = orderTotal
	}
	if discount < 0 {
		discount = 0
	}
	return discount
}

// ApplyPercentage returns the discount amount for a percentage-off rule.
func ApplyPercentage(total, pct float64) float64 {
	return total * (pct / 100)
}

// ComputeSimpleDiscount applies the basic percentage/fixed discount strategies shared
// between promotions and coupons. Returns the raw discount before clamping.
// Callers must call ClampDiscount on the result.
func ComputeSimpleDiscount(discountType string, discountValue, orderTotal float64) float64 {
	switch discountType {
	case "percentage", "percentage_off":
		return ApplyPercentage(orderTotal, discountValue)
	case "fixed", "fixed_amount", "flat", "amount":
		return discountValue
	default:
		// Unrecognized/misconfigured types must not silently apply a flat discount.
		return 0
	}
}
