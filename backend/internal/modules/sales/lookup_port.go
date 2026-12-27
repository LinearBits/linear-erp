package sales

import (
	"context"
	"errors"
	"maps"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// policyPort adapts the sales logic-engine policy functions to the neutral
// sales.policy capability so the POS plugin can evaluate discount/over-ring/
// return/checkout policies without importing this package.
type policyPort struct{}

// NewPolicyPort returns the sales.policy capability provider.
func NewPolicyPort() plugincaps.SalesPolicyPort { return policyPort{} }

func (policyPort) EvaluateDiscountApproval(ctx context.Context, discountPct float64, role string, saleTotal float64) plugincaps.DiscountApprovalResult {
	r := service.EvaluateSalesDiscountApproval(ctx, discountPct, role, saleTotal)
	return plugincaps.DiscountApprovalResult{
		RequiresManager: r.RequiresManager,
		AutoApprove:     r.AutoApprove,
		RejectionReason: r.RejectionReason,
		UsedLogic:       r.UsedLogic,
	}
}

func (policyPort) EvaluateOverringPolicy(ctx context.Context, amount float64, cashierRole, operation string) plugincaps.OverringPolicyResult {
	r := service.EvaluatePOSOverringPolicy(ctx, amount, cashierRole, operation)
	return plugincaps.OverringPolicyResult{
		RequiresManagerPin: r.RequiresManagerPin,
		RejectionReason:    r.RejectionReason,
		UsedLogic:          r.UsedLogic,
		Own:                r.Own,
	}
}

func (policyPort) EvaluateReturnPolicy(ctx context.Context, saleAgeDays int, reason string, itemCount int, returnValue float64) plugincaps.ReturnPolicyResult {
	r := service.EvaluatePOSReturnPolicy(ctx, saleAgeDays, reason, itemCount, returnValue)
	return plugincaps.ReturnPolicyResult{
		Allowed:          r.Allowed,
		RestockingFeePct: r.RestockingFeePct,
		RejectionReason:  r.RejectionReason,
		UsedLogic:        r.UsedLogic,
		Own:              r.Own,
	}
}

func (policyPort) EvaluateCheckoutValidate(ctx context.Context, itemCount int, cartTotal float64, paymentMethod string, amountReceived float64, customerID string) plugincaps.CheckoutValidateResult {
	r := service.EvaluatePOSCheckoutValidate(ctx, itemCount, cartTotal, paymentMethod, amountReceived, customerID)
	return plugincaps.CheckoutValidateResult{
		Valid:           r.Valid,
		RejectionReason: r.RejectionReason,
		UsedLogic:       r.UsedLogic,
	}
}

// pricingPort adapts the sales pricing engine to the neutral sales.pricing capability.
type pricingPort struct {
	engine *service.PricingEngine
}

// NewPricingPort returns the sales.pricing capability provider.
func NewPricingPort(repo plugincaps.CRUDPort, customerLookup plugincaps.CustomerLookupPort, catalogLookup plugincaps.CatalogLookupPort) plugincaps.SalesPricingPort {
	return pricingPort{engine: service.NewPricingEngine(repo, customerLookup, catalogLookup)}
}

func (p pricingPort) GetProductBase(ctx context.Context, productID string) (float64, map[string]any, float64, error) {
	return p.engine.GetProductBase(ctx, productID)
}

func (p pricingPort) ResolveVariantCatalogPrice(ctx context.Context, product map[string]any, variantID string) (float64, error) {
	return p.engine.ResolveVariantCatalogPrice(ctx, product, variantID)
}

func (p pricingPort) ApplyPriceList(ctx context.Context, productID, customerID, customerGroupID string, basePrice float64) (float64, string, bool, error) {
	return p.engine.ApplyPriceList(ctx, productID, customerID, customerGroupID, basePrice)
}

func (p pricingPort) ApplyPriceListWithContext(ctx context.Context, pricingCtx map[string]any, basePrice float64) (float64, string, bool, error) {
	return p.engine.ApplyPriceListWithContext(ctx, pricingCtx, basePrice)
}

func (p pricingPort) ApplyQuantityBreak(ctx context.Context, productID string, quantity, currentPrice float64) (float64, bool, error) {
	return p.engine.ApplyQuantityBreak(ctx, productID, quantity, currentPrice)
}

func (p pricingPort) ApplyCustomerDiscount(ctx context.Context, pricingCtx map[string]any, currentPrice float64) (float64, string, bool, error) {
	return p.engine.ApplyCustomerDiscount(ctx, pricingCtx, currentPrice)
}

// promotionsPort adapts the sales promotion engine to the neutral sales.promotions capability.
type promotionsPort struct {
	engine     *service.PromotionEngine
	repo       plugincaps.CRUDPort
	promotions plugincaps.PromotionsLookupPort
}

// NewPromotionsPort returns the sales.promotions capability provider.
func NewPromotionsPort(
	repo plugincaps.CRUDPort, promotions plugincaps.PromotionsLookupPort, customerLookup plugincaps.CustomerLookupPort, registry pluginkit.ServiceRegistry,
) plugincaps.SalesPromotionsPort {
	return promotionsPort{
		engine:     service.NewPromotionEngine(repo, promotions, customerLookup).WithSegments(registry),
		repo:       repo,
		promotions: promotions,
	}
}

func (p promotionsPort) MatchCartPromotions(ctx context.Context, input map[string]any) (map[string]any, error) {
	req, err := applyPromotionsRequestFromMap(input)
	if err != nil {
		return nil, err
	}
	// The table reads the rest of the cart too: what the rule was asked with
	// stays, and the match adds to it.
	out := map[string]any{"items": []map[string]any{}}
	maps.Copy(out, input)
	if service.CartIsMatched(ctx) || len(req.Items) == 0 {
		// Nothing to match: the sale is matching this cart itself, or the rule
		// is tried with totals alone.
		maps.Copy(out, map[string]any{
			"applied_promotions": []map[string]any{},
			"total_discount":     0.0,
			"cart_total":         toAdapterFloat(input["cart_total"]),
			"item_count":         toAdapterFloat(input["item_count"]),
			"channel":            req.Channel,
			"customer_group_id":  conv.AsString(input["customer_group_id"]),
			"customer_id":        req.CustomerID,
		})
		return out, nil
	}
	matched, err := p.engine.MatchPromotionsForApply(ctx, req)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, promotionContextFromMatch(matched))
	if matched.CustomerGroupID == "" {
		out["customer_group_id"] = conv.AsString(input["customer_group_id"])
	}
	return out, nil
}

func (p promotionsPort) ApplyPromotions(
	ctx context.Context,
	req plugincaps.ApplyPromotionsRequest,
) (*plugincaps.ApplyPromotionsResponse, error) {
	internal := types.ApplyPromotionsRequest{
		TenantID:   req.TenantID,
		CompanyID:  req.CompanyID,
		CustomerID: req.CustomerID,
		Channel:    req.Channel,
		Total:      decimal.NewFromFloat(req.Total),
		Coupons:    req.Coupons,
	}
	for _, item := range req.Items {
		internal.Items = append(internal.Items, types.LineItemDTO{
			ProductID: item.ProductID,
			VariantID: item.VariantID,
			Quantity:  item.Quantity,
			UnitPrice: decimal.NewFromFloat(item.UnitPrice),
			LineTotal: decimal.NewFromFloat(item.LineTotal),
		})
	}
	matched, err := p.engine.MatchPromotionsForApply(ctx, internal)
	if err != nil {
		return nil, err
	}
	out := &plugincaps.ApplyPromotionsResponse{
		TotalDiscount: matched.TotalDiscount,
		CartTotal:     matched.CartTotal,
		FinalTotal:    matched.CartTotal - matched.TotalDiscount,
	}
	for _, item := range matched.Items {
		out.Items = append(out.Items, plugincaps.PromotionLineItemDTO{
			ProductID: item.ProductID,
			VariantID: item.VariantID,
			Quantity:  item.Quantity,
			UnitPrice: item.UnitPrice.InexactFloat64(),
			LineTotal: item.LineTotal.InexactFloat64(),
		})
	}
	for _, promo := range matched.Applied {
		out.AppliedPromotions = append(out.AppliedPromotions, plugincaps.PromotionMatch{
			PromotionID:   promo.PromotionID,
			PromotionName: promo.PromotionName,
			Type:          promo.Type,
			Discount:      promo.Discount.InexactFloat64(),
			Description:   promo.Description,
		})
	}
	return out, nil
}

func (p promotionsPort) ListPriceLists(ctx context.Context, limit int) ([]map[string]any, error) {
	return p.listEntity(ctx, "PriceList", limit)
}

func (p promotionsPort) ListPromotions(ctx context.Context, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 1000
	}
	items, _, err := p.promotions.ListPromotions(ctx, scopedFilters(ctx), int32(limit), 0)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		// The promotions app is off for the company: the till has none to show.
		return nil, nil
	}
	return items, err
}

func (p promotionsPort) ListCoupons(ctx context.Context, limit int) ([]map[string]any, error) {
	return p.listEntity(ctx, "Coupon", limit)
}

func (p promotionsPort) listEntity(ctx context.Context, entity string, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 1000
	}
	return p.repo.ListData(ctx, entity, scopedFilters(ctx), int32(limit), 0)
}

func scopedFilters(ctx context.Context) map[string]any {
	scope := tenant.FromContext(ctx)
	filters := map[string]any{}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	return filters
}

// salesLookupPort adapts sale reads to plugincaps.SalesLookupPort.
type salesLookupPort struct {
	repo plugincaps.CRUDPort
	// pool runs the statistics the generic repository cannot express.
	pool db.Pool
}

// NewSalesLookupPort returns the sales.lookup capability provider.
