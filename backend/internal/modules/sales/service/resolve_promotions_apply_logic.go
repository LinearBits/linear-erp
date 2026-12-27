package service

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const promotionsApplyLogicKey = "promotions.apply"

type promotionsApplyPolicy struct {
	MaxTotalDiscountPct float64
	// AutoApply false leaves the cart only the promotions whose own coupon
	// code was given.
	AutoApply bool
	UsedLogic bool
	// Own marks the answer of a rule the company wrote.
	Own bool
}

type matchedCartKey struct{}

// CartIsMatched reports whether the rule on applying promotions is asked about
// a cart that is being matched right now. The rule's own step that matches a
// cart then hands it on as it was asked: to match it again would only price it
// a second time.
func CartIsMatched(ctx context.Context) bool {
	matched, _ := ctx.Value(matchedCartKey{}).(bool)
	return matched
}

// applyPolicy asks the rule on applying promotions about a cart whose
// promotions are matched.
func (e *PromotionEngine) applyPolicy(ctx context.Context, in promotionMatchInput, matched PromotionMatchResult) promotionsApplyPolicy {
	input := map[string]any{
		"cart_total":        matched.GoodsTotal,
		"channel":           cmp.Or(in.Channel, checkoutChannelTill),
		"customer_group_id": matched.CustomerGroupID,
		"item_count":        float64(len(matched.Items)),
	}
	if ownRule(ctx, promotionsApplyLogicKey) {
		e.addCartFacts(ctx, in, matched, input)
	}

	r := logicinvoke.Resolve(context.WithValue(ctx, matchedCartKey{}, true), promotionsApplyLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		return promotionsApplyPolicy{MaxTotalDiscountPct: 50, AutoApply: true}
	}
	if r.Error != "" || len(r.Output) == 0 {
		// A published rule that fails gives no discount (as the stacking and
		// discount-approval rules do), rather than every promotion.
		return promotionsApplyPolicy{UsedLogic: true, Own: r.Source.Own()}
	}

	out := promotionsApplyPolicy{MaxTotalDiscountPct: 50, AutoApply: true, UsedLogic: true, Own: r.Source.Own()}
	if v, ok := conv.AsFloat64(r.Output["max_total_discount_pct"]); ok && v >= 0 && !math.IsInf(v, 0) {
		out.MaxTotalDiscountPct = v
	}
	if v, ok := r.Output["auto_apply"].(bool); ok {
		out.AutoApply = v
	}
	return out
}

// addCartFacts fills in what a rule of the company's own may ask about the
// cart. The platform's rule is asked without them: its row for a VIP group
// would lower what such a group gets today.
func (e *PromotionEngine) addCartFacts(ctx context.Context, in promotionMatchInput, matched PromotionMatchResult, input map[string]any) {
	items := make([]any, len(matched.Items))
	for i, line := range matched.Items {
		item := map[string]any{
			"product_id": line.ProductID,
			"variant_id": line.VariantID,
			"quantity":   line.Quantity,
			"unit_price": line.UnitPrice.InexactFloat64(),
		}
		if product := matched.products[line.ProductID]; product != nil {
			item["sku"], item["name"] = product.SKU, product.Name
		}
		items[i] = item
	}
	codes := []any{}
	for _, code := range append(slices.Clone(in.CouponCodes), in.SaleCoupon) {
		if code = strings.ToUpper(strings.TrimSpace(code)); code != "" && !slices.Contains(codes, any(code)) {
			codes = append(codes, code)
		}
	}
	input["items"] = items
	input["coupons"] = codes
	input["customer_id"] = in.CustomerID
	input["customer_group"] = e.customerGroupName(ctx, matched.CustomerGroupID)
}

func (e *PromotionEngine) customerGroupName(ctx context.Context, id string) string {
	if e.repo == nil || id == "" {
		return ""
	}
	group, err := cachedRow(ctx, "CustomerGroup", id, func() (map[string]any, error) { return e.repo.Get(ctx, "CustomerGroup", id) })
	if err != nil {
		return ""
	}
	return stringFromMap(group, "name")
}
