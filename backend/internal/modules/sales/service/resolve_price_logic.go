package service

import (
	"github.com/shopspring/decimal"

	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const pricingResolveLogicKey = "pricing.resolve"

func (s *DefaultService) ResolvePrice(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResolvePrice")
	defer span.End()
	return s.resolvePriceWithLogic(ctx, req)
}

// pricingGraphChannels are the channels of the pricing.resolve rule (its input
// contract, catalog.pricingResolveInputSchema), by the channel a price is asked
// for: the order desk's screens say sales_order. A price asked for in no
// channel, or in another one, is the built-in engine's. Sent to the rule
// anyway, each priced line was refused by the contract and logged as an error
// before falling back.
var pricingGraphChannels = map[string]string{
	"pos": "pos", "web": "web", "wholesale": "wholesale", "api": "api",
	"sales": orderDeskChannel, "sales_order": orderDeskChannel,
}

// orderDeskChannel is where quotations, sales orders and invoices are written.
const orderDeskChannel = "sales"

func pricingGraphChannel(channel string) string {
	return pricingGraphChannels[strings.ToLower(strings.TrimSpace(channel))]
}

func (s *DefaultService) resolvePriceWithLogic(ctx context.Context, req types.ResolvePriceRequest) (*types.ResolvePriceResponse, error) {
	if out := s.publishedRulePrice(ctx, req, nil); out != nil {
		return out, nil
	}
	return s.pricing.ResolvePrice(ctx, req)
}

// publishedRulePrice is the price the company's (or tenant's) own
// pricing.resolve rule gives, or nil when none is published, it failed, or the
// channel is not one it prices. The platform's default rule never prices a
// sale: it is the example a company starts its own rule from. It takes a
// percentage off from ten units and knows no customer group, B2B tier,
// membership or price list break, so it gave away discounts nobody set and
// dropped the ones the company did set, at the till only. The order desk does
// not even ask it.
func (s *DefaultService) publishedRulePrice(
	ctx context.Context,
	req types.ResolvePriceRequest,
	prefetched map[string]map[string]any,
) *types.ResolvePriceResponse {
	channel, own := pricingGraphChannel(req.Channel), ownRule(ctx, pricingResolveLogicKey)
	if channel == "" || channel == orderDeskChannel && !own {
		return nil
	}
	input := buildPricingLogicInput(req)
	input["channel"] = channel
	if own {
		s.pricing.addRuleFacts(ctx, req, input)
	}
	r := logicinvoke.Resolve(ctx, pricingResolveLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic || r.Error != "" || len(r.Output) == 0 || r.Source == logicinvoke.SourcePlatform {
		return nil
	}
	out, err := mapLogicOutputToResolvePrice(r.Output, req)
	if err != nil || out == nil {
		return nil
	}
	out.FinalPrice = unitForLineTotal(*out, s.pricing.priceDecimals(ctx, req))
	minPrice, err := s.productMinPrice(ctx, req.ProductID, prefetched)
	if err != nil {
		// The engine prices the line instead, and reports the failed read.
		return nil
	}
	applyMinPriceGuard(ctx, out, req, minPrice)
	return out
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

// addRuleFacts fills in what a rule may ask about the customer and the request
// did not say. A till and an order desk name the customer alone, so a rule for a
// customer group, a region or a price list never matched there. The built-in
// engine looks the group and the list up itself and is given none of this.
func (e *PricingEngine) addRuleFacts(ctx context.Context, req types.ResolvePriceRequest, input map[string]any) {
	if e == nil || e.repo == nil {
		return
	}
	scope, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return
	}
	ctx = withPricingRequestCache(ctx)
	word := func(entity, id, field string) string {
		if strings.TrimSpace(id) == "" {
			return ""
		}
		row, err := e.getCachedEntity(ctx, entity, id)
		if err != nil {
			return ""
		}
		return stringFromMap(row, field)
	}
	groupID, listID := req.CustomerGroupID, req.PriceListID
	if listID == "" && req.ActivePriceListID != nil {
		listID = *req.ActivePriceListID
	}
	memberPct := 0.0
	if customerID := strings.TrimSpace(req.CustomerID); customerID != "" {
		if custRow, err := e.customerPricingRecord(ctx, customerID); err == nil {
			ownGroup, ownList := customerPricingFields(custRow)
			if groupID == "" {
				groupID = ownGroup
			}
			if listID == "" && req.ActivePriceListID == nil {
				listID = ownList
			}
		}
		if pct, err := e.membershipDiscountPct(ctx, scope.TenantID, scope.CompanyID, customerID, e.companyNow(ctx, scope.CompanyID)); err == nil {
			memberPct = pct
		}
	}
	input["customer_group_id"] = groupID
	input["customer_group"] = word("CustomerGroup", groupID, "name")
	input["region"] = cmp.Or(strings.TrimSpace(req.Region), word("Customer", req.CustomerID, "country"), word("Company", scope.CompanyID, "country"))
	input["price_list_id"] = listID
	input["member_discount_pct"] = memberPct
}

// priceDecimals is how many decimals the prices of the request's company have.
func (e *PricingEngine) priceDecimals(ctx context.Context, req types.ResolvePriceRequest) int {
	scope, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if e == nil || err != nil {
		return companyPriceDecimals(ctx, nil, "")
	}
	return companyPriceDecimals(ctx, e.repo, scope.CompanyID)
}

// unitForLineTotal is the unit price of a rule's answer. Everything that sells
// charges unit price times quantity, so a line total the unit price does not
// come to (three for 10) sets the unit price: the shortest that does (3.333).
func unitForLineTotal(out types.ResolvePriceResponse, decimals int) decimal.Decimal {
	quantity, places := decimal.NewFromFloat(out.Quantity), int32(decimals)
	if !quantity.IsPositive() {
		return out.FinalPrice
	}
	total := out.LineTotal.Round(places)
	makes := func(unit decimal.Decimal) bool { return unit.Mul(quantity).Round(places).Equal(total) }
	if makes(out.FinalPrice) {
		return out.FinalPrice
	}
	exact := out.LineTotal.Div(quantity)
	for more := range int32(10) {
		if unit := exact.Round(places + more); makes(unit) {
			return unit
		}
	}
	return exact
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

// productMinPrice is the product's own min_price (0 when it has none):
// prefetched rows first, else the catalog.
func (s *DefaultService) productMinPrice(ctx context.Context, productID string, prefetched map[string]map[string]any) (float64, error) {
	if row := prefetched[productID]; row != nil {
		return conv.ToFloat64(row["min_price"]), nil
	}
	if s.pricing == nil || s.pricing.catalogLookup == nil {
		return 0, nil
	}
	row, err := s.pricing.productRecord(ctx, productID)
	if err != nil && !apperr.IsClientStatus(err) {
		return 0, err
	}
	return conv.ToFloat64(row["min_price"]), nil
}
