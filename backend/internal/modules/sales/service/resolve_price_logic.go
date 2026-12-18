package service

import (
	"github.com/shopspring/decimal"

	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const pricingResolveLogicKey = "pricing.resolve"

func (s *DefaultService) ResolvePrice(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResolvePrice")
	defer span.End()
	return s.resolvePriceWithLogic(ctx, req)
}

// pricingGraphChannels are the selling channels the pricing.resolve rule
// prices (its input contract, catalog.pricingResolveInputSchema). A
// back-office document (quotation, order, invoice: channel "sales" or none)
// is priced by the built-in engine. Sent to the rule anyway, each priced line
// was refused by the contract and logged as an error before falling back.
var pricingGraphChannels = map[string]bool{"pos": true, "web": true, "wholesale": true, "api": true}

func pricingGraphTakesChannel(channel string) bool {
	return pricingGraphChannels[strings.ToLower(strings.TrimSpace(channel))]
}

func (s *DefaultService) resolvePriceWithLogic(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	if !pricingGraphTakesChannel(req.Channel) {
		return s.pricing.ResolvePrice(ctx, req)
	}
	input := buildPricingLogicInput(req)
	r := logicinvoke.Resolve(ctx, pricingResolveLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if r.UsedLogic && r.Error == "" && len(r.Output) > 0 {
		if logicOut, mapErr := mapLogicOutputToResolvePrice(r.Output, req); mapErr == nil && logicOut != nil {
			applyMinPriceGuard(ctx, logicOut, req, s.productMinPrice(ctx, req.ProductID, nil))
			return logicOut, nil
		}
	}
	return s.pricing.ResolvePrice(ctx, req)
}

func buildPricingLogicInput(req types.ResolvePriceRequest) map[string]any {
	input := map[string]any{
		"product_id":        req.ProductID,
		"variant_id":        req.VariantID,
		"quantity":          req.Quantity,
		"customer_id":       req.CustomerID,
		"customer_group_id": req.CustomerGroupID,
		"channel":           strings.TrimSpace(req.Channel),
		"region":            strings.TrimSpace(req.Region),
	}
	if req.PriceListID != "" {
		input["price_list_id"] = req.PriceListID
	}
	if req.DefaultPriceListID != "" {
		input["default_price_list_id"] = req.DefaultPriceListID
	}
	if req.ActivePriceListID != nil {
		input["active_price_list_id"] = *req.ActivePriceListID
	}
	if mode := strings.ToLower(strings.TrimSpace(req.PriceListFilterMode)); mode != "" {
		input["price_list_filter_mode"] = mode
		input["allowed_price_list_ids"] = stringSliceFromAny(req.AllowedPriceListIDs)
	}
	return input
}

func mapLogicOutputToResolvePrice(logic map[string]any, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	if logic == nil {
		return nil, fmt.Errorf("empty logic output")
	}
	out := types.ResolvePriceResponse{
		ProductID:   req.ProductID,
		VariantID:   req.VariantID,
		Quantity:    req.Quantity,
		PriceSource: "logic_graph",
	}
	if v, ok := logic["product_id"].(string); ok && v != "" {
		out.ProductID = v
	}
	if v, ok := logic["variant_id"].(string); ok && v != "" {
		out.VariantID = v
	}
	hasFinalPrice := false
	if v, ok := logicinvoke.FloatOutput(logic, "final_price"); ok && v >= 0 {
		out.FinalPrice = decimal.NewFromFloat(v)
		hasFinalPrice = true
	}
	if src, ok := logicinvoke.StringOutput(logic, "price_source"); ok {
		out.PriceSource = src
	}
	if v, ok := logicinvoke.FloatOutput(logic, "quantity"); ok && v > 0 {
		out.Quantity = v
	}
	if v, ok := logicinvoke.FloatOutput(logic, "line_total"); ok && v >= 0 {
		out.LineTotal = decimal.NewFromFloat(v)
	} else if hasFinalPrice && out.FinalPrice.GreaterThanOrEqual(decimal.Zero) {
		qty := out.Quantity
		if qty <= 0 {
			qty = req.Quantity
		}
		if qty <= 0 {
			qty = 1
		}
		out.LineTotal = out.FinalPrice.Mul(decimal.NewFromFloat(qty))
	}
	if v, ok := logicinvoke.FloatOutput(logic, "base_price"); ok && v >= 0 {
		out.BasePrice = decimal.NewFromFloat(v)
	}
	if out.ProductID == "" {
		return nil, fmt.Errorf("logic output missing product_id")
	}
	if !hasFinalPrice {
		return nil, fmt.Errorf("logic output missing final_price")
	}
	if out.Quantity <= 0 {
		out.Quantity = req.Quantity
		if out.Quantity <= 0 {
			out.Quantity = 1
		}
	}
	return &out, nil
}

// productMinPrice is the product's own min_price (0 when it has none or
// cannot be read): prefetched rows first, else the catalog.
func (s *DefaultService) productMinPrice(ctx context.Context, productID string, prefetched map[string]map[string]any) float64 {
	if row := prefetched[productID]; row != nil {
		return conv.ToFloat64(row["min_price"])
	}
	if s.pricing == nil || s.pricing.catalogLookup == nil {
		return 0
	}
	row, err := s.pricing.productRecord(ctx, productID)
	if err != nil || row == nil {
		return 0
	}
	return conv.ToFloat64(row["min_price"])
}
