package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// serviceChargeOn is the company's service charge on goods sold as orderType, 0
// when none applies.
func serviceChargeOn(p saleParams, rule possettings.ServiceCharge, orderType string, goods float64) float64 {
	if !rule.AppliesTo(orderType) {
		return 0
	}
	return saleRound(p, goods*rule.Pct/100)
}

// quotedLine is a line of a quote with what its tax is worked out from.
type quotedLine struct {
	amount plugincaps.OrderQuoteAmount
	tax    plugincaps.LineTaxInput
}

// QuoteOrder prices an order that is not rung up yet the way checkout prices a
// sale to nobody in particular without a discount (reconcileSaleTotals), and
// writes nothing.
func (s *DefaultService) QuoteOrder(ctx context.Context, rawType string, items []plugincaps.OrderQuoteLine) (*plugincaps.OrderQuote, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	orderType, err := saleOrderType(rawType)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, apperr.Validation("an order must include at least one item")
	}
	ctx = withPricingRequestCache(ctx)
	p, err := s.resolveSalePricing(ctx, saleParams{TenantID: scope.TenantID, CompanyID: scope.CompanyID, OrderType: orderType})
	if err != nil {
		return nil, err
	}
	lines, err := s.quoteLines(ctx, p, items)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(p.Currency)
	out := &plugincaps.OrderQuote{Currency: p.Currency, PricesIncludeTax: p.PricesIncludeTax}
	taxes := make([]plugincaps.LineTaxInput, 0, len(lines)+1)
	var goodsMinor int64
	for _, line := range lines {
		minor, ok := money.ToMinorChecked(line.amount.Gross, decimals)
		if !ok || minor < 0 || minor > math.MaxInt64-goodsMinor {
			return nil, apperr.Validation("the order's total exceeds the supported range")
		}
		goodsMinor += minor
		out.Lines = append(out.Lines, line.amount)
		taxes = append(taxes, line.tax)
	}
	out.Subtotal = money.FromMinor(goodsMinor, decimals)
	rules, err := s.companyPosSettings(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return nil, err
	}
	if out.ServiceCharge = serviceChargeOn(p, rules.ServiceCharge, orderType, out.Subtotal); out.ServiceCharge > 0 {
		charge := plugincaps.LineTaxInput{Net: out.ServiceCharge, PriceIncludesTax: p.PricesIncludeTax}
		if !rules.ServiceCharge.Taxed {
			charge.TaxCategory = plugincaps.TaxCategoryExempt
		}
		taxes = append(taxes, charge)
		goodsMinor += saleMinor(p, out.ServiceCharge)
	}
	totals, err := s.saleTaxAndTotal(ctx, p, taxes, goodsMinor, decimals)
	if err != nil {
		return nil, err
	}
	out.Tax, out.Total = money.FromMinor(totals.taxMinor, decimals), money.FromMinor(totals.total, decimals)
	return out, nil
}

func (s *DefaultService) quoteLines(ctx context.Context, p saleParams, items []plugincaps.OrderQuoteLine) ([]quotedLine, error) {
	productIDs, variantIDs, plain := map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}
	for i, item := range items {
		if strings.TrimSpace(item.ProductID) == "" || !(item.Quantity > 0) || math.IsInf(item.Quantity, 0) {
			return nil, apperr.Validation(fmt.Sprintf("line %d needs a product and a positive quantity", i+1))
		}
		productIDs[item.ProductID] = struct{}{}
		if item.VariantID != "" {
			variantIDs[item.VariantID] = struct{}{}
		} else {
			plain[item.ProductID] = struct{}{}
		}
	}
	products, productTax, notSold, err := s.loadProductsByIDs(ctx, p.TenantID, p.CompanyID, productIDs)
	if err != nil {
		return nil, err
	}
	variants, variantTax, variantNotSold, err := s.loadVariantsByIDs(ctx, variantIDs)
	if err != nil {
		return nil, err
	}
	withVariants, err := s.productsWithVariants(ctx, p.TenantID, p.CompanyID, plain)
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(p.Currency)
	out := make([]quotedLine, 0, len(items))
	for _, item := range items {
		product := products[item.ProductID]
		if product == nil {
			return nil, apperr.Validation("unknown or inaccessible product: " + item.ProductID)
		}
		settings := productTax[item.ProductID]
		why := notSold[item.ProductID]
		switch variant := variants[item.VariantID]; {
		case item.VariantID == "":
			if _, has := withVariants[item.ProductID]; has {
				return nil, apperr.Validation("product " + product.Name + " has variants: choose the variant")
			}
		case variant == nil || variant.ProductID != item.ProductID:
			return nil, apperr.Validation("unknown or inaccessible product variant: " + item.VariantID)
		default:
			if why == "" {
				why = variantNotSold[item.VariantID]
			}
			if own, ok := variantTax[item.VariantID]; ok {
				settings = own
			}
		}
		if why != "" {
			return nil, apperr.Validation(product.Name + " " + why + " and cannot be sold").
				WithDetails(map[string]any{"reason": "product_not_sellable", "product_id": item.ProductID})
		}
		unit, err := s.saleLineUnitPrice(ctx, p, types.ProcessSaleItem{ProductID: item.ProductID, VariantID: item.VariantID, Quantity: item.Quantity})
		if err != nil {
			return nil, err
		}
		if len(item.ModifierOptionIDs) > 0 {
			delta, err := s.resolveSaleModifierDelta(ctx, s.Repo(), p.TenantID, p.CompanyID, item.ModifierOptionIDs, decimals)
			if err != nil {
				return nil, err
			}
			unit = money.Round(unit+delta, decimals)
		}
		if math.IsNaN(unit) || math.IsInf(unit, 0) || unit < 0 {
			return nil, apperr.Validation("invalid catalog price for product: " + item.ProductID)
		}
		gross := money.Round(item.Quantity*unit, decimals)
		out = append(out, quotedLine{
			amount: plugincaps.OrderQuoteAmount{Unit: unit, Gross: gross},
			tax: plugincaps.LineTaxInput{
				Net: gross, PriceIncludesTax: p.PricesIncludeTax, TaxRate: settings.Rate, TaxCategory: settings.Category,
			},
		})
	}
	return out, nil
}

// ListPrices is what the till's grid shows: one of each item for nobody in
// particular.
func (s *DefaultService) ListPrices(ctx context.Context, items []plugincaps.OrderQuoteLine) ([]float64, error) {
	if len(items) == 0 {
		return nil, nil
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	req := types.ResolveBulkPricesRequest{TenantID: scope.TenantID, CompanyID: scope.CompanyID, Channel: "pos"}
	for _, item := range items {
		req.Items = append(req.Items, types.ResolvePriceRequest{ProductID: item.ProductID, VariantID: item.VariantID, Quantity: 1})
	}
	resolved, err := s.ResolveBulkPrices(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(resolved.Items) != len(items) {
		return nil, apperr.Internal("the price list answered for another number of items", nil)
	}
	out := make([]float64, len(items))
	for i, item := range resolved.Items {
		if item.Error == "" {
			out[i] = item.FinalPrice.InexactFloat64()
		}
	}
	return out, nil
}

var _ plugincaps.OrderQuotePort = (*DefaultService)(nil)
