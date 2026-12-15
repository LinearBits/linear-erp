package service

import (
	"math"
	"time"

	"github.com/shopspring/decimal"

	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
)

// isPromoValid checks the validity window (whole-day rule in the company's
// timezone, see validitywindow) and the minimum order amount. Whether the
// promotion is live (status active, not archived) is promotionRecord.Usable.
func isPromoValid(promo types.Promotion, now time.Time, cartTotal float64, loc *time.Location) bool {
	if !validitywindow.Contains(promo.StartsAt, promo.EndsAt, now, loc) {
		return false
	}
	return !decimal.NewFromFloat(cartTotal).LessThan(promo.MinOrderAmount)
}

func checkMaxUses(promo types.Promotion) bool {
	if promo.MaxUses <= 0 {
		return true
	}
	return promo.CurrentUses < promo.MaxUses
}

// computePromoDiscount is the discount promo grants on its eligible lines
// (eligibleTotal is their sum), capped by max_discount_amount and the lines.
func computePromoDiscount(promo types.Promotion, eligibleTotal float64, items []types.LineItemDTO) float64 {
	var discount float64
	switch promo.PromotionType {
	case "buy_x_get_y":
		discount = computeBuyXGetY(promo, items)
	case "tiered_discount":
		discount = computeTieredDiscount(promo, eligibleTotal)
	default:
		discount = salesdomain.ComputeSimpleDiscount(promo.PromotionType, promo.DiscountValue.InexactFloat64(), eligibleTotal)
	}
	return salesdomain.ClampDiscount(discount, eligibleTotal, promo.MaxDiscountAmount.InexactFloat64())
}

// computeBuyXGetY discounts get_quantity units for every completed group of
// (buy_quantity paid + get_quantity free) units of a line.
func computeBuyXGetY(promo types.Promotion, items []types.LineItemDTO) float64 {
	buyQty, getQty := promo.BuyQuantity, promo.GetQuantity
	if buyQty < 1 || getQty < 1 {
		return 0
	}
	groupSize := buyQty + getQty
	discount := 0.0
	for _, item := range items {
		groups := math.Floor(item.Quantity / groupSize)
		discount += groups * getQty * item.UnitPrice.InexactFloat64()
	}
	return discount
}

func computeTieredDiscount(promo types.Promotion, cartTotal float64) float64 {
	total := decimal.NewFromFloat(cartTotal)
	var best *types.PromotionTier
	for i := range promo.Tiers {
		tier := &promo.Tiers[i]
		if total.LessThan(tier.MinAmount) {
			continue
		}
		if best == nil || tier.MinAmount.GreaterThan(best.MinAmount) ||
			(tier.MinAmount.Equal(best.MinAmount) && tier.Percentage.GreaterThan(best.Percentage)) {
			best = tier
		}
	}
	if best == nil {
		return 0
	}
	return cartTotal * (best.Percentage.InexactFloat64() / 100)
}
