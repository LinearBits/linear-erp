package service

import (
	"context"
	"maps"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// PromotionEngine evaluates promotions against cart items and returns
// calculated discounts.
type PromotionEngine struct {
	repo           plugincaps.CRUDPort
	promotions     plugincaps.PromotionsLookupPort
	customerLookup plugincaps.CustomerLookupPort
	// linePrice, when set, prices a preview line as checkout will: the
	// pricing engine's price for the customer, not the bare catalog price.
	linePrice func(ctx context.Context, req types.ResolvePriceRequest) (float64, error)
	// segments, when set, answers which segments a customer is in, for the
	// promotions that are for some. Without it such a promotion is for nobody.
	segments func(ctx context.Context, customerID string) ([]string, error)
}

func NewPromotionEngine(repo plugincaps.CRUDPort, promotions plugincaps.PromotionsLookupPort, customerLookup plugincaps.CustomerLookupPort) *PromotionEngine {
	return &PromotionEngine{repo: repo, promotions: promotions, customerLookup: customerLookup}
}

// WithSegments lets the engine keep promotions to the members of customer
// segments, which the customers module knows.
func (e *PromotionEngine) WithSegments(registry pluginkit.ServiceRegistry) *PromotionEngine {
	e.segments = func(ctx context.Context, customerID string) ([]string, error) {
		port, on, err := pluginkit.ResolveOptional(ctx, registry, pluginkit.CustomerSegmentsCapability)
		if err != nil || !on {
			return nil, err
		}
		return port.SegmentsOf(ctx, customerID)
	}
	return e
}

// ApplyPromotions previews the promotions checkout would grant for the cart.
func (e *PromotionEngine) ApplyPromotions(
	ctx context.Context,
	req types.ApplyPromotionsRequest,
) (*types.ApplyPromotionsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PromotionEngine.ApplyPromotions")
	defer span.End()
	ctx = withPricingRequestCache(logging.WithOperation(ctx, "sales", "ApplyPromotions"))

	in, err := e.pricedPromotionInput(ctx, req)
	if err != nil {
		return nil, err
	}
	matched, policy, err := e.grantPromotions(ctx, in)
	if err != nil {
		return nil, err
	}

	decimals := int32(matched.decimals)
	applied, totalDiscount := capPromotionDiscounts(matched, policy, decimals)
	cut := "the other promotions already take off as much as this cart may get"
	if len(applied) == 0 {
		cut = "no promotion may take anything off this cart"
	}
	for _, p := range matched.Applied[len(applied):] {
		matched.Rejected[p.PromotionID] = cut
	}
	maps.DeleteFunc(matched.Rejected, func(_, reason string) bool { return reason == promotionNotActive })
	cartTotal := decimal.NewFromFloat(matched.CartTotal).Round(decimals)
	return &types.ApplyPromotionsResponse{
		Items:             matched.Items,
		AppliedPromotions: applied,
		TotalDiscount:     totalDiscount,
		CartTotal:         cartTotal,
		FinalTotal:        cartTotal.Sub(totalDiscount),
		Rejected:          matched.Rejected,
		LeftOut:           matched.leftOut,
	}, nil
}

func capPromotionDiscounts(matched PromotionMatchResult, policy promotionsApplyPolicy, decimals int32) ([]types.PromotionMatch, decimal.Decimal) {
	cap := decimal.NewFromFloat(matched.GoodsTotal).Round(decimals)
	if policy.MaxTotalDiscountPct >= 0 {
		rate := decimal.NewFromFloat(policy.MaxTotalDiscountPct).Shift(-2)
		cap = decimal.Min(cap, cap.Mul(rate))
	}
	var applied []types.PromotionMatch
	total := decimal.Zero
	remaining := cap.RoundFloor(decimals)
	for _, promotion := range matched.Applied {
		if !remaining.IsPositive() {
			break
		}
		promotion.Discount = decimal.Min(promotion.Discount, remaining)
		applied = append(applied, promotion)
		total = total.Add(promotion.Discount)
		remaining = remaining.Sub(promotion.Discount)
	}
	return withPromotionLines(applied, matched.lineWeights, decimals), total
}

// promotionDecimals is the company's ISO 4217 minor units (2 unless JPY/KWD
// and the rest of the table say otherwise). A missing
// company keeps 2; one that cannot be read is an error.
func promotionDecimals(ctx context.Context, repo plugincaps.CRUDPort, companyID string) (int, error) {
	if repo == nil || strings.TrimSpace(companyID) == "" {
		return 2, nil
	}
	d, err := plugincaps.CompanyDecimals(ctx, companyCachingCRUD{repo}, companyID)
	if apperr.IsClientStatus(err) {
		return 2, nil
	}
	return d, err
}

func (s *DefaultService) ApplyPromotions(
	ctx context.Context,
	req types.ApplyPromotionsRequest,
) (*types.ApplyPromotionsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ApplyPromotions")
	defer span.End()
	return s.promos.ApplyPromotions(ctx, req)
}
