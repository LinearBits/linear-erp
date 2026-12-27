package service

import (
	"context"
	"fmt"
	"strings"

	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetProductBase loads a product and returns pricing base fields for logic graphs.
func (e *PricingEngine) GetProductBase(ctx context.Context, productID string) (basePrice float64, product map[string]any, cost float64, err error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.GetProductBase")
	defer span.End()
	if productID == "" {
		return 0, nil, 0, apperr.Validation("product_id is required")
	}
	var raw map[string]any
	raw, err = e.productRecord(ctx, productID)
	if err != nil {
		return 0, nil, 0, catalogReadError(err, "product", productID)
	}
	p, err := conv.ToStructResult[types.Product](raw)
	if err != nil {
		return 0, nil, 0, fmt.Errorf("map product: %w", err)
	}
	product = map[string]any{
		"id":    p.ID,
		"price": p.Price,
		"name":  p.Name,
	}
	if p.CostPrice > 0 {
		product["cost_price"] = p.CostPrice
		cost = p.CostPrice
	}
	return p.Price, product, cost, nil
}

// ResolveVariantCatalogPrice returns the catalog unit price for an optional variant.
func (e *PricingEngine) ResolveVariantCatalogPrice(ctx context.Context, product map[string]any, variantID string) (float64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ResolveVariantCatalogPrice")
	defer span.End()
	if variantID == "" {
		return salesdomain.ResolveVariantCatalogUnitPriceFromMaps(product, nil), nil
	}
	var raw map[string]any
	var lookupErr error
	raw, lookupErr = e.variantRecord(ctx, variantID)
	if lookupErr != nil {
		return 0, catalogReadError(lookupErr, "product_variant", variantID)
	}
	return salesdomain.ResolveVariantCatalogUnitPriceFromMaps(product, raw), nil
}

// ApplyPriceList resolves price list overrides using full pricing context from logic graphs.
func (e *PricingEngine) ApplyPriceListWithContext(ctx context.Context, pricingCtx map[string]any, basePrice float64) (float64, string, bool, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ApplyPriceListWithContext")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, "", false, err
	}
	listCtx := priceListResolveContextFromMap(pricingCtx)
	productID := strings.TrimSpace(stringFromMap(pricingCtx, "product_id"))
	if productID == "" {
		return basePrice, "base_price", false, nil
	}
	price, source, ok, err := e.findPriceListPrice(ctx, resolved.TenantID, productID, listCtx, e.companyNow(ctx, resolved.CompanyID))
	if err != nil {
		return 0, "", false, err
	}
	if !ok {
		return basePrice, "base_price", false, nil
	}
	return price, source, true, nil
}

// ApplyPriceList resolves price list overrides for a product line.
func (e *PricingEngine) ApplyPriceList(
	ctx context.Context,
	productID, customerID, customerGroupID string,
	basePrice float64,
) (listPrice float64, priceSource string, found bool, err error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ApplyPriceList")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, "", false, err
	}
	customerPriceListID := ""
	if customerGroupID == "" && customerID != "" {
		row, err := e.customerPricingRecord(ctx, customerID)
		if err != nil {
			return 0, "", false, err
		}
		if row != nil {
			customerGroupID, customerPriceListID = customerPricingFields(row)
		}
	}
	listCtx := priceListResolveContext{
		CustomerGroupID:     customerGroupID,
		CustomerPriceListID: customerPriceListID,
	}
	price, source, ok, err := e.findPriceListPrice(ctx, resolved.TenantID, productID, listCtx, e.companyNow(ctx, resolved.CompanyID))
	if err != nil {
		return 0, "", false, err
	}
	if !ok {
		return basePrice, "base_price", false, nil
	}
	return price, source, true, nil
}

// ApplyQuantityBreak returns a lower quantity-break price when applicable.
func (e *PricingEngine) ApplyQuantityBreak(
	ctx context.Context,
	productID string,
	quantity, currentPrice float64,
) (finalPrice float64, applied bool, err error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ApplyQuantityBreak")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, false, err
	}
	price, ok, err := e.findQuantityBreakPrice(ctx, resolved.TenantID, productID, quantity, priceListResolveContext{}, e.companyNow(ctx, resolved.CompanyID))
	if err != nil {
		return 0, false, err
	}
	if !ok || price >= currentPrice {
		return currentPrice, false, nil
	}
	return price, true, nil
}

// ApplyCustomerDiscount takes the customer's standing discount off a unit
// price, as ResolvePrice does.
func (e *PricingEngine) ApplyCustomerDiscount(ctx context.Context, pricingCtx map[string]any, currentPrice float64) (float64, string, bool, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.PricingEngine.ApplyCustomerDiscount")
	defer span.End()
	customerID := strings.TrimSpace(stringFromMap(pricingCtx, "customer_id"))
	if customerID == "" || currentPrice <= 0 {
		return currentPrice, "", false, nil
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, "", false, err
	}
	ctx = withPricingRequestCache(ctx)
	groupID := strings.TrimSpace(stringFromMap(pricingCtx, "customer_group_id"))
	if groupID == "" {
		rec, err := e.customerPricingRecord(ctx, customerID)
		if err != nil {
			return 0, "", false, err
		}
		groupID, _ = customerPricingFields(rec)
	}
	price, source, used := e.standingDiscount(ctx, resolved.TenantID, resolved.CompanyID, customerID, groupID, currentPrice, e.companyNow(ctx, resolved.CompanyID))
	return price, source, used, nil
}
