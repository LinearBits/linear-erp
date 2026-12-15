package service

import (
	"math"
	"time"

	"github.com/shopspring/decimal"

	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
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
	discount := 0.0
	for _, item := range items {
		discount += buyXGetYLineDiscount(promo, item)
	}
	return discount
}

func buyXGetYLineDiscount(promo types.Promotion, item types.LineItemDTO) float64 {
	buyQty, getQty := promo.BuyQuantity, promo.GetQuantity
	if buyQty < 1 || getQty < 1 {
		return 0
	}
	groups := math.Floor(item.Quantity / (buyQty + getQty))
	return groups * getQty * item.UnitPrice.InexactFloat64()
}

// promotionLineWeight is one eligible cart line in the split of a
// promotion's discount; index is the line's position in the cart.
type promotionLineWeight struct {
	index  int
	weight float64
}

// promoLineWeight weighs an eligible line in its promotion's discount: the
// units it gets free for buy X get Y, else its amount.
func promoLineWeight(promo types.Promotion, item types.LineItemDTO) float64 {
	if promo.PromotionType == "buy_x_get_y" {
		return buyXGetYLineDiscount(promo, item)
	}
	return item.LineTotal.InexactFloat64()
}

// withPromotionLines splits each promotion's (capped) discount over the cart
// lines it applies to, in minor units by largest remainder.
func withPromotionLines(applied []types.PromotionMatch, weights map[string][]promotionLineWeight, decimals int32) []types.PromotionMatch {
	for k := range applied {
		lines := weights[applied[k].PromotionID]
		if len(lines) == 0 {
			continue
		}
		w := make([]float64, len(lines))
		for i, l := range lines {
			w[i] = l.weight
		}
		shares := money.Allocate(applied[k].Discount.Shift(decimals).Round(0).IntPart(), w)
		out := make([]types.PromotionLineShare, 0, len(lines))
		for i, l := range lines {
			if shares[i] != 0 {
				out = append(out, types.PromotionLineShare{Index: l.index, Discount: decimal.New(shares[i], -decimals)})
			}
		}
		applied[k].Lines = out
	}
	return applied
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
