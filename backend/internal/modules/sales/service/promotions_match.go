package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PromotionMatchResult holds cart lines and matched promotions before policy caps.
type PromotionMatchResult struct {
	Items     []types.LineItemDTO
	Applied   []types.PromotionMatch
	CartTotal float64
	// GoodsTotal is CartTotal less gift card value: what promotions are
	// judged and capped on.
	GoodsTotal      float64
	TotalDiscount   float64
	CustomerID      string
	CustomerGroupID string
	Channel         string
	// Rejected explains, per in-scope promotion id, why it did not apply.
	Rejected map[string]string
	// lineWeights, per matched promotion id, weighs the cart lines (by
	// position in Items) its discount is split over.
	lineWeights map[string][]promotionLineWeight
	products    map[string]*types.Product
	decimals    int
	// names, per in-scope promotion id, is what people know it by.
	names map[string]string
	// combines and entered say, per matched promotion id, whether it may be
	// combined with others and whether its own coupon code was given.
	combines map[string]bool
	entered  map[string]bool
	// leftOut are the promotions a stacking rule of the company's own kept
	// out, with its reason.
	leftOut []types.PromotionLeftOut
	// refusedBy, per rejected promotion id, is the key of the company's own
	// rule that turned it down.
	refusedBy map[string]string
}

// promotionMatchInput is a cart whose lines are already priced by the server.
type promotionMatchInput struct {
	TenantID    string
	CompanyID   string
	CustomerID  string
	Channel     string
	Items       []types.LineItemDTO
	CouponCodes []string
	// SaleCoupon is the code a sale at checkout carries beside its promotions:
	// the rule on applying promotions knows it, and it unlocks no promotion.
	SaleCoupon string
	// AlreadyClaimed lists promotions this sale already holds a use of (resume),
	// so their own claim does not count against max_uses.
	AlreadyClaimed map[string]bool
	// Only, when non-nil, restricts evaluation (and stacking) to these
	// promotions: checkout verifies exactly the promotions the client claims.
	Only map[string]bool
	// ClaimedWithCode lists the promotions the client claims together with a
	// coupon code, which need not be the promotion's own.
	ClaimedWithCode map[string]bool
	// products are the lines' catalog rows when pricing them already read
	// them; nil makes the match read them (see cartProducts).
	products map[string]*types.Product
}

// MatchPromotionsForApply prices the cart from the catalog, then matches the
// company's usable promotions to it and applies the stack policy.
func (e *PromotionEngine) MatchPromotionsForApply(
	ctx context.Context,
	req types.ApplyPromotionsRequest,
) (PromotionMatchResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PromotionEngine.MatchPromotionsForApply")
	defer span.End()
	ctx = withPricingRequestCache(ctx)
	in, err := e.pricedPromotionInput(ctx, req)
	if err != nil {
		return PromotionMatchResult{Channel: req.Channel}, err
	}
	return e.matchPromotions(ctx, in)
}

// pricedPromotionInput validates the cart (every line needs a product and a
// positive quantity) and replaces client prices with catalog prices.
func (e *PromotionEngine) pricedPromotionInput(ctx context.Context, req types.ApplyPromotionsRequest) (promotionMatchInput, error) {
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return promotionMatchInput{}, err
	}
	if len(req.Items) == 0 {
		return promotionMatchInput{}, apperr.Validation("items array is required")
	}
	for _, item := range req.Items {
		if strings.TrimSpace(item.ProductID) == "" {
			return promotionMatchInput{}, apperr.Validation("every promotion cart line needs a product_id")
		}
		if !(item.Quantity > 0) || math.IsInf(item.Quantity, 0) {
			return promotionMatchInput{}, apperr.Validation("promotion cart line quantities must be positive")
		}
	}
	items, products, err := e.catalogPricedLines(ctx, resolved.TenantID, resolved.CompanyID, req.Items)
	if err != nil {
		return promotionMatchInput{}, err
	}
	items, err = e.customerPricedLines(ctx, resolved.TenantID, resolved.CompanyID, req, items)
	if err != nil {
		return promotionMatchInput{}, err
	}
	return promotionMatchInput{
		TenantID:    resolved.TenantID,
		CompanyID:   resolved.CompanyID,
		CustomerID:  req.CustomerID,
		Channel:     req.Channel,
		Items:       items,
		CouponCodes: req.Coupons,
		products:    products,
	}, nil
}

// customerPricedLines reprices catalog-priced lines with the pricing engine
// (price lists, quantity breaks, customer tiers), as checkout prices them, so
// a promotion the preview grants is the one checkout verifies.
func (e *PromotionEngine) customerPricedLines(ctx context.Context, tenantID, companyID string, req types.ApplyPromotionsRequest, items []types.LineItemDTO) ([]types.LineItemDTO, error) {
	if e.linePrice == nil {
		return items, nil
	}
	channel := strings.TrimSpace(req.Channel)
	// An order from the online page is paid at the till, at the till's prices.
	if channel == "" || channel == checkoutChannelOnline {
		channel = checkoutChannelTill
	}
	for i, item := range items {
		unit, err := e.linePrice(ctx, types.ResolvePriceRequest{
			TenantID: tenantID, CompanyID: companyID, ProductID: item.ProductID, VariantID: item.VariantID,
			CustomerID: req.CustomerID, Quantity: item.Quantity, Channel: channel,
		})
		if err != nil {
			return nil, err
		}
		items[i].UnitPrice = decimal.NewFromFloat(unit)
		items[i].LineTotal = decimal.NewFromFloat(unit * item.Quantity)
	}
	return items, nil
}

// catalogPricedLines replaces client unit prices with catalog prices so promotion
// discounts are never computed from a client-supplied price. It also returns
// the products it read, and leaves their rows in the request's pricing cache.
func (e *PromotionEngine) catalogPricedLines(
	ctx context.Context,
	tenantID, companyID string,
	items []types.LineItemDTO,
) ([]types.LineItemDTO, map[string]*types.Product, error) {
	out := make([]types.LineItemDTO, len(items))
	if e.repo == nil {
		for i, item := range items {
			out[i] = item
			out[i].LineTotal = item.UnitPrice.Mul(decimal.NewFromFloat(item.Quantity))
		}
		return out, nil, nil
	}
	productIDs := make([]string, 0, len(items))
	variantIDs := make([]string, 0)
	for _, item := range items {
		productIDs = append(productIDs, item.ProductID)
		if item.VariantID != "" {
			variantIDs = append(variantIDs, item.VariantID)
		}
	}
	products, err := listScopedByIDs[types.Product](ctx, e.repo, "Product", tenantID, companyID, productIDs)
	if err != nil {
		return nil, nil, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.load_products_failed", "sales.promotion_engine", "price_cart", err)
	}
	variants, err := listScopedByIDs[types.ProductVariant](ctx, e.repo, "ProductVariant", tenantID, companyID, variantIDs)
	if err != nil {
		return nil, nil, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.load_variants_failed", "sales.promotion_engine", "price_cart", err)
	}
	for i, item := range items {
		product, ok := products[item.ProductID]
		if !ok {
			return nil, nil, apperr.Validation("unknown or inaccessible product: " + item.ProductID)
		}
		var variant *types.ProductVariant
		if item.VariantID != "" {
			v, vok := variants[item.VariantID]
			if !vok || v.ProductID != item.ProductID {
				return nil, nil, apperr.Validation("unknown or inaccessible product variant: " + item.VariantID)
			}
			variant = v
		}
		unit := catalogLineUnitPriceTyped(product, variant, item.Quantity)
		out[i] = types.LineItemDTO{
			ProductID: item.ProductID,
			VariantID: item.VariantID,
			Quantity:  item.Quantity,
			UnitPrice: decimal.NewFromFloat(unit),
			LineTotal: decimal.NewFromFloat(unit * item.Quantity),
		}
	}
	return out, products, nil
}

// matchPromotions matches the company's promotions to the cart and keeps the
// ones that go together.
func (e *PromotionEngine) matchPromotions(ctx context.Context, in promotionMatchInput) (PromotionMatchResult, error) {
	out, err := e.eligiblePromotions(ctx, in)
	if err != nil {
		return out, err
	}
	out.combine(ctx)
	return out, nil
}

// grantPromotions are the promotions the cart gets: of the ones it qualifies
// for, those the rule on applying promotions leaves it, and of these the ones
// that go together.
func (e *PromotionEngine) grantPromotions(ctx context.Context, in promotionMatchInput) (PromotionMatchResult, promotionsApplyPolicy, error) {
	out, err := e.eligiblePromotions(ctx, in)
	if err != nil {
		return out, promotionsApplyPolicy{}, err
	}
	policy := e.applyPolicy(ctx, in, out)
	if !policy.AutoApply {
		out.Applied = slices.DeleteFunc(out.Applied, func(p types.PromotionMatch) bool {
			// The platform's rule turns promotions off only where it gives
			// nothing: there a claim with any code comes to nothing by itself.
			if out.entered[p.PromotionID] || !policy.Own && in.ClaimedWithCode[p.PromotionID] {
				return false
			}
			out.reject(p.PromotionID, "promotions are not applied automatically for this cart", promotionsApplyLogicKey)
			return true
		})
	}
	out.combine(ctx)
	return out, policy, nil
}

// combine keeps the matched promotions that go together and adds them up.
func (m *PromotionMatchResult) combine(ctx context.Context) {
	kept, ruled := applyPromotionStacking(ctx, m.GoodsTotal, m.Applied, m.combines, m.Rejected)
	if ruled {
		for _, p := range m.Applied {
			if p.PromotionID != kept[0].PromotionID {
				reason := m.Rejected[p.PromotionID]
				m.reject(p.PromotionID, reason, promotionsStackPolicyLogicKey)
				m.leftOut = append(m.leftOut, types.PromotionLeftOut{PromotionID: p.PromotionID, PromotionName: p.PromotionName, Reason: reason})
			}
		}
	}
	m.Applied = kept
	totalDiscount := 0.0
	for _, p := range kept {
		totalDiscount += p.Discount.InexactFloat64()
	}
	m.TotalDiscount = money.Round(min(totalDiscount, m.GoodsTotal), m.decimals)
}

// reject notes why a promotion does not apply and which rule decided it.
func (m *PromotionMatchResult) reject(promotionID, reason, rule string) {
	m.Rejected[promotionID] = reason
	if m.refusedBy == nil {
		m.refusedBy = map[string]string{}
	}
	m.refusedBy[promotionID] = rule
}

// eligiblePromotions evaluates the company's usable promotions against
// server-priced cart lines, each on its own. It never reads client prices and
// never applies a coupon-gated promotion without its code.
func (e *PromotionEngine) eligiblePromotions(ctx context.Context, in promotionMatchInput) (PromotionMatchResult, error) {
	out := PromotionMatchResult{
		Items:      in.Items,
		CustomerID: in.CustomerID,
		Channel:    in.Channel,
		Rejected:   map[string]string{},
		names:      map[string]string{},
		combines:   map[string]bool{},
		entered:    map[string]bool{},
	}
	cartTotal := 0.0
	for _, item := range in.Items {
		cartTotal += item.LineTotal.InexactFloat64()
	}
	out.CartTotal = cartTotal
	// Gift card value is loaded in full: a promotion's threshold, its lines
	// and its discount are judged on the goods only.
	products, err := e.cartProducts(ctx, in)
	if err != nil {
		return out, err
	}
	out.products = products
	goods, goodsIndex := discountableLines(in.Items, products)
	out.lineWeights = map[string][]promotionLineWeight{}
	goodsTotal := 0.0
	for _, item := range goods {
		goodsTotal += item.LineTotal.InexactFloat64()
	}
	out.GoodsTotal = goodsTotal

	customerGroupID := ""
	if in.CustomerID != "" && e.customerLookup != nil {
		cust, err := e.customerLookup.GetCustomer(ctx, in.CustomerID)
		if err != nil && !apperr.IsClientStatus(err) {
			return out, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.customer_failed", "sales.promotion_engine", "get_customer", err)
		}
		if err == nil && cust != nil {
			customerGroupID = cust.CustomerGroupID
		}
	}
	out.CustomerGroupID = customerGroupID

	promos, err := loadCompanyPromotions(ctx, e.promotions, in.TenantID, in.CompanyID)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.list_failed", "sales.promotion_engine", "list_all", err)
	}
	if in.Only != nil {
		kept := promos[:0]
		for _, promo := range promos {
			if in.Only[promo.ID] {
				kept = append(kept, promo)
			}
		}
		promos = kept
	}
	segments, err := e.customerSegments(ctx, promos, in.CustomerID)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.segments_failed", "sales.promotion_engine", "segments", err)
	}
	categories := lineCategories(products, promos)
	sort.Slice(promos, func(i, j int) bool {
		if promos[i].Priority != promos[j].Priority {
			return promos[i].Priority > promos[j].Priority
		}
		return promos[i].ID < promos[j].ID
	})

	now := sellingTime(ctx)
	loc := companyLocation(ctx, e.repo, in.CompanyID)
	decimals, err := promotionDecimals(ctx, e.repo, in.CompanyID)
	if err != nil {
		return out, err
	}
	out.decimals = decimals
	out.Applied = make([]types.PromotionMatch, 0)
	for _, promo := range promos {
		out.names[promo.ID] = promo.Name
		if reason := promotionIneligibility(promo, now, loc, goodsTotal, in.CouponCodes, customerGroupID, in.AlreadyClaimed[promo.ID]); reason != "" {
			out.Rejected[promo.ID] = reason
			continue
		}
		if len(promo.CustomerSegmentIDs) > 0 && !slices.ContainsFunc(promo.CustomerSegmentIDs, func(id string) bool { return slices.Contains(segments, id) }) {
			out.Rejected[promo.ID] = "customer is not in an eligible segment"
			continue
		}
		if promo.MaxUsesPerCustomer > 0 && !in.AlreadyClaimed[promo.ID] {
			customerID := strings.TrimSpace(in.CustomerID)
			if customerID == "" {
				out.Rejected[promo.ID] = "promotion requires a customer for its per-customer limit"
				continue
			}
			used, err := countCustomerPromotionUses(ctx, e.repo, in.TenantID, in.CompanyID, customerID, promo.ID)
			if err != nil {
				return out, err
			}
			if used >= int64(promo.MaxUsesPerCustomer) {
				out.Rejected[promo.ID] = "promotion has reached its limit for this customer"
				continue
			}
		}
		eligibleIndexes := promotionEligibleIndexes(promo.Promotion, goods, categories)
		if len(eligibleIndexes) == 0 {
			out.Rejected[promo.ID] = "no cart line qualifies for this promotion"
			continue
		}
		eligibleItems := make([]types.LineItemDTO, len(eligibleIndexes))
		weights := make([]promotionLineWeight, len(eligibleIndexes))
		for k, i := range eligibleIndexes {
			eligibleItems[k] = goods[i]
			weights[k] = promotionLineWeight{index: goodsIndex[i], weight: promoLineWeight(promo.Promotion, goods[i])}
		}
		eligibleTotal := 0.0
		for _, item := range eligibleItems {
			eligibleTotal += item.LineTotal.InexactFloat64()
		}
		discount := money.Round(computePromoDiscount(promo.Promotion, eligibleTotal, eligibleItems), out.decimals)
		if discount <= 0 {
			out.Rejected[promo.ID] = "promotion yields no discount for this cart"
			continue
		}
		out.Applied = append(out.Applied, types.PromotionMatch{
			PromotionID:   promo.ID,
			PromotionName: promo.Name,
			Type:          promo.PromotionType,
			Discount:      decimal.NewFromFloat(discount),
			Description:   promo.Description,
		})
		out.combines[promo.ID] = promo.Stackable
		out.entered[promo.ID] = couponCodeMatches(promo.CouponCode, in.CouponCodes)
		out.lineWeights[promo.ID] = weights
	}
	return out, nil
}

// customerSegments are the segments of the customer, read only when one of the
// promotions asks for them.
func (e *PromotionEngine) customerSegments(ctx context.Context, promos []promotionRecord, customerID string) ([]string, error) {
	asked := slices.ContainsFunc(promos, func(p promotionRecord) bool { return len(p.CustomerSegmentIDs) > 0 })
	if !asked || strings.TrimSpace(customerID) == "" || e.segments == nil {
		return nil, nil
	}
	return e.segments(ctx, customerID)
}

const promotionNotActive = "promotion is not active"

// promotionIneligibility returns why promo cannot apply to this cart, or "".
func promotionIneligibility(
	promo promotionRecord,
	now time.Time,
	loc *time.Location,
	cartTotal float64,
	couponCodes []string,
	customerGroupID string,
	alreadyClaimed bool,
) string {
	if !promo.Usable {
		return promotionNotActive
	}
	if !isPromoValid(promo.Promotion, now, cartTotal, loc) {
		return "promotion is outside its validity window or below its minimum purchase"
	}
	if !alreadyClaimed && !checkMaxUses(promo.Promotion) {
		return "promotion has reached its maximum number of uses"
	}
	if promo.RequiresCouponCode && !couponCodeMatches(promo.CouponCode, couponCodes) {
		return "promotion requires its coupon code"
	}
	if len(promo.CustomerGroupIDs) > 0 {
		matched := false
		for _, g := range promo.CustomerGroupIDs {
			if customerGroupID != "" && g == customerGroupID {
				matched = true
				break
			}
		}
		if !matched {
			return "customer is not in an eligible customer group"
		}
	}
	return ""
}

func couponCodeMatches(required string, supplied []string) bool {
	required = strings.TrimSpace(required)
	if required == "" {
		return false
	}
	for _, code := range supplied {
		if strings.EqualFold(strings.TrimSpace(code), required) {
			return true
		}
	}
	return false
}

// applyPromotionStacking keeps only the best promotion when any applied
// promotion is not stackable, or when the published stack policy forbids the
// combination; every dropped promotion gets a rejection reason. A rule of the
// company's own that names promotions that may not be combined decides on them
// too. ruled is set when such a rule turned the combination down.
func applyPromotionStacking(
	ctx context.Context,
	cartTotal float64,
	applied []types.PromotionMatch,
	stackable map[string]bool,
	rejected map[string]string,
) (kept []types.PromotionMatch, ruled bool) {
	if len(applied) <= 1 {
		return applied, false
	}
	combination, said := promotionsCombinable, ""
	for _, p := range applied {
		if !stackable[p.PromotionID] {
			combination = promotionsNotCombinable
			break
		}
	}
	if combination == promotionsCombinable || ownRuleNames(ctx, promotionsStackPolicyLogicKey, promotionsNotCombinable, promotionsCombinable) {
		policy := evaluatePromotionStackPolicy(ctx, cartTotal, applied, combination)
		if policy.Allowed {
			return applied, false
		}
		if ruled = policy.Own; ruled {
			said = ruleWords(policy.RejectionReason)
		}
	}
	kept = keepHighestPromotion(applied)
	for _, p := range applied {
		if p.PromotionID != kept[0].PromotionID {
			rejected[p.PromotionID] = cmp.Or(said, "promotion cannot be combined with the other promotions on this cart")
		}
	}
	return kept, ruled
}

// promotionMatchSummary formats why a claimed promotion was not verified.
func promotionMatchSummary(promotionID string, m PromotionMatchResult) string {
	if reason, ok := m.Rejected[promotionID]; ok && reason != "" {
		name := promotionID
		if known := strings.TrimSpace(m.names[promotionID]); known != "" {
			name = strconv.Quote(known)
		}
		return fmt.Sprintf("promotion %s cannot be applied: %s", name, reason)
	}
	return fmt.Sprintf("promotion %s is not available for this company", promotionID)
}
