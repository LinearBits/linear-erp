package service

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// verifiedSalePromotion is the applied_promotions entry persisted on the sale
// and claimed by claimAppliedPromotions: server-verified, server amounts.
type verifiedSalePromotion struct {
	PromotionID   string  `json:"promotion_id"`
	PromotionName string  `json:"promotion_name"`
	Type          string  `json:"type"`
	Discount      float64 `json:"discount"`
	Description   string  `json:"description,omitempty"`
	CouponCode    string  `json:"coupon_code,omitempty"`
}

// verifySaleAppliedPromotions recomputes, from catalog-priced sale lines, the
// promotions the server grants this cart and checks every promotion the client
// claims in applied_promotions against them. A claim the server does not grant
// fails the sale with 409 and the reason, so the cashier removes the promotion
// instead of it silently becoming a manual discount. It returns the verified
// promotional discount (server amounts, after the apply policy cap), the
// verified payload that replaces the client's applied_promotions, and how much
// of the discount each sale line carries: a promotion sits on the lines it
// applies to, not where the client puts it.
func (s *DefaultService) verifySaleAppliedPromotions(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
	saleItems []types.SaleItem,
) (float64, []byte, []float64, error) {
	claimed := appliedPromotionEntries(p.AppliedPromos)
	if len(claimed) == 0 {
		return 0, nil, nil, nil
	}
	if s.promos == nil {
		return 0, nil, nil, apperr.ServiceUnavailable("promotion verification is unavailable; please retry")
	}

	lines := make([]types.LineItemDTO, 0, len(saleItems))
	for _, item := range saleItems {
		lines = append(lines, types.LineItemDTO{
			ProductID: item.ProductID,
			VariantID: item.ProductVariantID,
			Quantity:  item.Quantity,
			UnitPrice: decimal.NewFromFloat(item.UnitPrice),
			LineTotal: decimal.NewFromFloat(item.Quantity * item.UnitPrice),
		})
	}
	codes := make([]string, 0, len(claimed))
	only := make(map[string]bool, len(claimed))
	for _, c := range claimed {
		only[c.PromotionID] = true
		if c.CouponCode != "" {
			codes = append(codes, c.CouponCode)
		}
	}
	alreadyClaimed, err := salePromotionClaimIDs(ctx, repo, p.TenantID, p.SaleID)
	if err != nil {
		return 0, nil, nil, err
	}

	matched, err := s.promos.matchPromotions(ctx, promotionMatchInput{
		TenantID:       p.TenantID,
		CompanyID:      p.CompanyID,
		CustomerID:     p.CustomerID,
		Channel:        "pos",
		Items:          lines,
		CouponCodes:    codes,
		AlreadyClaimed: alreadyClaimed,
		Only:           only,
	})
	if err != nil {
		return 0, nil, nil, err
	}

	granted := make(map[string]types.PromotionMatch, len(matched.Applied))
	for _, m := range matched.Applied {
		granted[m.PromotionID] = m
	}
	policy := evaluatePromotionsApplyPolicy(ctx, matched.GoodsTotal, "pos", matched.CustomerGroupID, float64(len(lines)))
	if !policy.AutoApply {
		explicitPromoIDs := make(map[string]bool, len(claimed))
		for _, c := range claimed {
			if c.CouponCode != "" && c.PromotionID != "" {
				explicitPromoIDs[c.PromotionID] = true
			}
		}
		kept := make(map[string]types.PromotionMatch, len(granted))
		for id, m := range granted {
			if explicitPromoIDs[id] {
				kept[id] = m
				continue
			}
			matched.Rejected[id] = "promotions are not applied automatically for this cart"
		}
		granted = kept
	}
	capped, total := capPromotionDiscounts(matched, policy, int32(money.Decimals(p.Currency)))
	amounts := make(map[string]decimal.Decimal, len(capped))
	lineShares := make(map[string][]types.PromotionLineShare, len(capped))
	for _, m := range capped {
		amounts[m.PromotionID] = m.Discount
		lineShares[m.PromotionID] = m.Lines
	}
	perLine := make([]float64, len(saleItems))

	verified := make([]verifiedSalePromotion, 0, len(claimed))
	for _, c := range claimed {
		m, ok := granted[c.PromotionID]
		if !ok {
			reason := promotionMatchSummary(c.PromotionID, matched)
			logging.DomainEvent(ctx, "sales.promotion.claim_not_granted",
				slog.String("sale_id", p.SaleID),
				slog.String("promotion_id", c.PromotionID),
				slog.String("reason", reason),
			)
			return 0, nil, nil, apperr.Conflict(reason + "; remove it from the cart and try again")
		}
		amount := amounts[c.PromotionID]
		if !amount.IsPositive() {
			continue
		}
		for _, share := range lineShares[c.PromotionID] {
			if share.Index >= 0 && share.Index < len(perLine) {
				perLine[share.Index] += share.Discount.InexactFloat64()
			}
		}
		verified = append(verified, verifiedSalePromotion{
			PromotionID:   m.PromotionID,
			PromotionName: m.PromotionName,
			Type:          m.Type,
			Discount:      amount.InexactFloat64(),
			Description:   m.Description,
			CouponCode:    c.CouponCode,
		})
	}
	if len(verified) == 0 {
		return 0, nil, nil, nil
	}
	payload, err := json.Marshal(verified)
	if err != nil {
		return 0, nil, nil, err
	}
	return total.InexactFloat64(), payload, perLine, nil
}
