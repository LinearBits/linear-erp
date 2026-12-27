// Package docpricing prices commercial documents (quotations, sales orders,
// invoices) on the server from their lines. A line is quantity × unit price
// less its discount; the header discount is spread over the lines by their
// amount; the tax engine taxes what remains of each line; the total is the
// subtotal (lines less the header discount) plus the tax. When the company's
// prices include tax, the tax is backed out of the lines instead of added on
// top: the total is what the lines ask, and the subtotal is it less the tax.
// Amounts are rounded to the document currency's minor units, and every split
// is done in minor units so the parts add up.
package docpricing

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// MaxLines is the most lines a document may have.
const MaxLines = 500

// Line is what a document line says about its price. Discount is a fixed
// amount, or a percentage of the line when DiscountType is "percent". A line
// without a product (a service described in words) pays the company's
// general tax. TaxRate is the rate the document states for the line (0 charges
// none), over its product's; nil when it states none.
type Line struct {
	ProductID    string
	VariantID    string
	Quantity     float64
	UnitPrice    float64
	Discount     float64
	DiscountType string
	TaxRate      *float64
	// PackQuantity and PackPrice price a line entered in packs: packs times the
	// price of one, instead of quantity times unit price.
	PackQuantity float64
	PackPrice    float64
	// Channel is where the line is sold or bought (plugincaps.TaxChannelSales
	// and so on), for the company's own tax rule. Price sets it; a purchase
	// order totals itself, and its lines name none.
	Channel string
}

func (l Line) gross(decimals int) float64 {
	if l.PackQuantity > 0 {
		return money.Round(packs.Amount(l.PackQuantity, l.PackPrice), decimals)
	}
	return money.Round(l.Quantity*l.UnitPrice, decimals)
}

// Pricing is how a document is priced: in a currency with Decimals minor
// units, with or without tax in its prices. A TaxExempt document (its
// customer is tax exempt, or its supplier charges none) taxes no line: every
// line is priced as an exempt product is, so with tax-inclusive prices the
// price asked is the price paid. Channel is the lines' (Line.Channel), a sales
// document's when empty.
type Pricing struct {
	Decimals         int
	PricesIncludeTax bool
	TaxExempt        bool
	Channel          string
}

// CompanyPricing is the pricing of a document in currency (the company's base
// currency when empty) under the company's prices_include_tax setting.
func CompanyPricing(ctx context.Context, crud plugincaps.CRUDPort, companyID, currency string) (Pricing, error) {
	company, err := crud.Get(ctx, "Company", companyID)
	if err != nil {
		return Pricing{}, err
	}
	if company == nil {
		return Pricing{}, apperr.NotFound("Company", companyID)
	}
	if strings.TrimSpace(currency) == "" {
		currency = conv.AsString(company["currency"])
	}
	return Pricing{Decimals: money.Decimals(currency), PricesIncludeTax: conv.ToBool(company["prices_include_tax"])}, nil
}

// CustomerTaxExempt reports whether the customer is tax exempt
// (customers.tax_exempt). No customer, or one not found, is not exempt.
func CustomerTaxExempt(ctx context.Context, crud plugincaps.CRUDPort, customerID string) (bool, error) {
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return false, nil
	}
	customer, err := crud.Get(ctx, "Customer", customerID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return customer != nil && conv.ToBool(customer["tax_exempt"]), nil
}

// SupplierTaxExempt reports whether the supplier charges no tax
// (vendors.tax_treatment). No supplier, or one not found, charges it.
func SupplierTaxExempt(ctx context.Context, crud plugincaps.CRUDPort, supplierID string) (bool, error) {
	supplierID = strings.TrimSpace(supplierID)
	if supplierID == "" {
		return false, nil
	}
	supplier, err := crud.Get(ctx, "Vendor", supplierID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return !plugincaps.VendorChargesTax(conv.AsString(supplier["tax_treatment"])), nil
}

// PricedLine is a line's derived amounts.
type PricedLine struct {
	// DiscountType is the normalized type: "" (a fixed amount) or "percent".
	DiscountType string
	// Subtotal is the line less its own discount (before the header
	// discount), before tax: with tax-inclusive prices the line's tax is taken
	// out of it.
	Subtotal float64
	// Tax is the line's part of the document tax.
	Tax float64
	// Rate is the percent it was taxed at, every rule together.
	Rate float64
	// Taxes splits Tax over the rules that levied it.
	Taxes []RuleTax
}

// RuleTax is the part of a line's tax one tax rule levied.
type RuleTax struct {
	RuleID string  `json:"rule_id"`
	Name   string  `json:"name,omitempty"`
	Rate   float64 `json:"rate"`
	Amount float64 `json:"amount"`
}

// Result is a priced document. Total is always Subtotal plus Tax.
type Result struct {
	Lines    []PricedLine
	Subtotal float64
	Tax      float64
	Total    float64
}

// Taxer is the tax engine's tax on each line's net, added on top of it or,
// when pricesIncludeTax, backed out of it.
type Taxer func(ctx context.Context, lines []Line, nets []float64, pricesIncludeTax bool) ([]plugincaps.LineTax, error)

// Price validates the lines and derives the document's amounts.
func Price(ctx context.Context, lines []Line, discount float64, pricing Pricing, taxer Taxer) (Result, error) {
	if len(lines) > MaxLines {
		return Result{}, apperr.Validation(fmt.Sprintf("a document has at most %d lines", MaxLines))
	}
	d := pricing.Decimals
	out := Result{Lines: make([]PricedLine, len(lines))}
	gross := make([]float64, len(lines))
	var sum float64
	for i := range lines {
		priced, err := priceLine(lines[i], d)
		if err != nil {
			return Result{}, err
		}
		out.Lines[i] = priced
		gross[i] = priced.Subtotal
		sum += priced.Subtotal
		if _, ok := money.ToMinorChecked(sum, d); !ok {
			return Result{}, apperr.Validation("document amount exceeds the supported range")
		}
	}
	sumMinor := money.ToMinor(sum, d)
	discountMinor, discountOK := money.ToMinorChecked(discount, d)
	if !(discount >= 0) || !discountOK || discountMinor > sumMinor {
		return Result{}, apperr.Validation("the discount must be between zero and the lines' amount")
	}
	// What the lines ask less the header discount: before tax, or with it
	// when prices include tax. In minor units, like the discount's spread over
	// the lines, so a discount finer than the currency rounds once.
	asked := money.FromMinor(sumMinor-discountMinor, d)
	if len(lines) > 0 {
		nets := DiscountedNets(gross, discountMinor, d)
		taxes := make([]plugincaps.LineTax, len(lines))
		if !pricing.TaxExempt {
			taxed := slices.Clone(lines)
			for i := range taxed {
				taxed[i].Channel = cmp.Or(pricing.Channel, plugincaps.TaxChannelSales)
			}
			var err error
			if taxes, err = taxer(ctx, taxed, nets, pricing.PricesIncludeTax); err != nil {
				return Result{}, err
			}
		}
		if len(taxes) != len(lines) {
			return Result{}, fmt.Errorf("tax engine returned %d line taxes for %d lines", len(taxes), len(lines))
		}
		for _, t := range taxes {
			if t.Tax < 0 {
				return Result{}, apperr.Validation("document tax cannot be negative")
			}
			out.Tax += t.Tax
			if _, ok := money.ToMinorChecked(out.Tax, d); !ok {
				return Result{}, apperr.Validation("document tax exceeds the supported range")
			}
		}
		out.Tax = money.Round(out.Tax, d)
		for i, lineTax := range DistributeTax(out.Tax, taxes, nets, d) {
			out.Lines[i].Tax, out.Lines[i].Rate = lineTax, taxes[i].Rate
			out.Lines[i].Taxes = RuleTaxes(taxes[i], lineTax, d)
			if pricing.PricesIncludeTax {
				out.Lines[i].Subtotal = money.Round(out.Lines[i].Subtotal-lineTax, d)
			}
		}
	}
	if pricing.PricesIncludeTax {
		out.Subtotal = money.Round(asked-out.Tax, d)
		if out.Subtotal < 0 {
			return Result{}, apperr.Validation("document tax exceeds the included price")
		}
	} else {
		out.Subtotal = asked
	}
	out.Total = money.Round(out.Subtotal+out.Tax, d)
	if _, ok := money.ToMinorChecked(out.Total, d); !ok {
		return Result{}, apperr.Validation("document total exceeds the supported range")
	}
	return out, nil
}

func priceLine(l Line, d int) (PricedLine, error) {
	switch {
	case !(l.Quantity > 0) || math.IsInf(l.Quantity, 0):
		return PricedLine{}, apperr.Validation("line quantity must be greater than zero")
	case !(l.UnitPrice >= 0) || math.IsInf(l.UnitPrice, 0):
		return PricedLine{}, apperr.Validation("line unit price cannot be negative")
	case !(l.Discount >= 0) || math.IsInf(l.Discount, 0):
		return PricedLine{}, apperr.Validation("line discount cannot be negative")
	}
	gross := l.gross(d)
	grossMinor, ok := money.ToMinorChecked(gross, d)
	if !ok {
		return PricedLine{}, apperr.Validation("line amount exceeds the supported range")
	}
	discount := l.Discount
	out := PricedLine{}
	switch strings.ToLower(strings.TrimSpace(l.DiscountType)) {
	case "", "fixed":
	case "percent":
		if l.Discount > 100 {
			return PricedLine{}, apperr.Validation("a line discount percentage cannot exceed 100")
		}
		out.DiscountType = "percent"
		discount = gross * l.Discount / 100
	default:
		return PricedLine{}, apperr.Validation(fmt.Sprintf("unknown line discount type %q", l.DiscountType))
	}
	discountMinor, ok := money.ToMinorChecked(discount, d)
	if !ok {
		return PricedLine{}, apperr.Validation("line discount exceeds the supported range")
	}
	if discountMinor > grossMinor {
		return PricedLine{}, apperr.Validation("a line discount cannot exceed the line amount")
	}
	out.Subtotal = money.Round(gross-discount, d)
	return out, nil
}

// CatalogTaxer taxes lines with the tax engine from their products' (or
// variants') tax settings: a variant's own settings, else its product's.
func CatalogTaxer(catalog plugincaps.CatalogLookupPort, tax plugincaps.TaxCalculationPort) Taxer {
	return catalogTaxer(catalog, tax, false)
}

// CatalogTaxerWithArchived behaves like CatalogTaxer while also resolving
// archived products and variants (for fulfilling an existing order or layaway
// whose goods were archived after the commitment was accepted).
func CatalogTaxerWithArchived(catalog plugincaps.CatalogLookupPort, tax plugincaps.TaxCalculationPort) Taxer {
	return catalogTaxer(catalog, tax, true)
}

func catalogTaxer(catalog plugincaps.CatalogLookupPort, tax plugincaps.TaxCalculationPort, includeArchived bool) Taxer {
	return func(ctx context.Context, lines []Line, nets []float64, pricesIncludeTax bool) ([]plugincaps.LineTax, error) {
		products, variants := map[string]struct{}{}, map[string]struct{}{}
		for _, l := range lines {
			if l.ProductID == "" {
				continue
			}
			products[l.ProductID] = struct{}{}
			if l.VariantID != "" {
				variants[l.VariantID] = struct{}{}
			}
		}
		var productExtra, variantExtra map[string]any
		if includeArchived {
			productExtra = map[string]any{"include_archived": true}
			variantExtra = map[string]any{"include_archived": true, "include_archived_products": true}
		}
		productSettings, err := catalogTaxSettings(ctx, products, catalog.ListProductRecords, true, productExtra)
		if err != nil {
			return nil, err
		}
		variantSettings, err := catalogTaxSettings(ctx, variants, catalog.ListVariantRecords, false, variantExtra)
		if err != nil {
			return nil, err
		}
		inputs := make([]plugincaps.LineTaxInput, len(lines))
		for i, l := range lines {
			channel := cmp.Or(l.Channel, plugincaps.TaxChannelPurchase)
			if l.ProductID == "" {
				inputs[i] = plugincaps.LineTaxInput{Net: nets[i], PriceIncludesTax: pricesIncludeTax, TaxRate: l.TaxRate, Channel: channel}
				continue
			}
			settings, ok := variantSettings[l.VariantID]
			if !ok {
				if settings, ok = productSettings[l.ProductID]; !ok {
					return nil, apperr.Validation(fmt.Sprintf("product %s was not found", l.ProductID))
				}
			}
			if l.TaxRate != nil {
				settings = TaxSettings{Rate: l.TaxRate}
			}
			inputs[i] = plugincaps.LineTaxInput{
				Net: nets[i], PriceIncludesTax: pricesIncludeTax, TaxRate: settings.Rate, TaxCategory: settings.Category, Channel: channel,
			}
		}
		taxes, err := tax.LineTaxes(ctx, inputs)
		return taxes, err
	}
}

// catalogTaxSettings reads the tax settings of catalog rows by id. Rows
// without settings of their own are kept only when keepUnset (products); a
// variant without them is left out, so its product's apply.
func catalogTaxSettings(
	ctx context.Context,
	ids map[string]struct{},
	list func(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error),
	keepUnset bool,
	extra map[string]any,
) (map[string]TaxSettings, error) {
	out := map[string]TaxSettings{}
	if len(ids) == 0 {
		return out, nil
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	filter := map[string]any{"id": map[string]any{"$in": idList}}
	for k, v := range extra {
		filter[k] = v
	}
	rows, _, err := list(ctx, filter, int32(len(idList)), 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if settings, set := TaxSettingsFromRow(row); set || keepUnset {
			out[conv.AsString(row["id"])] = settings
		}
	}
	return out, nil
}

// TaxSettings are a catalog row's tax settings: its own rate (nil when unset;
// 0 zero-rates it) and its tax category.
type TaxSettings struct {
	Rate     *float64
	Category string
}

// TaxSettingsFromRow reads a product or variant row's tax_rate and
// tax_category; set is false when the row has neither.
func TaxSettingsFromRow(row map[string]any) (settings TaxSettings, set bool) {
	if v, ok := row["tax_rate"]; ok && v != nil {
		if rate, ok := conv.AsFloat64(v); ok {
			settings.Rate, set = &rate, true
		}
	}
	if c := strings.TrimSpace(conv.AsString(row["tax_category"])); c != "" {
		settings.Category, set = c, true
	}
	return settings, set
}

// DistributeTax spreads a document's tax over its lines in proportion to each
// line's tax (by net when no line is taxed), in minor units of a currency with
// the given decimals, so the line taxes sum to it.
func DistributeTax(totalTax float64, lineTaxes []plugincaps.LineTax, nets []float64, decimals int) []float64 {
	weights := make([]float64, len(lineTaxes))
	anyTax := false
	for i, t := range lineTaxes {
		weights[i] = math.Max(0, t.Tax)
		anyTax = anyTax || weights[i] > 0
	}
	if !anyTax {
		weights = nets
	}
	parts := money.Allocate(money.ToMinor(math.Max(0, totalTax), decimals), weights)
	out := make([]float64, len(parts))
	for i, m := range parts {
		out[i] = money.FromMinor(m, decimals)
	}
	return out
}

// RuleTaxes splits a line's booked tax over the rules that levied it, in
// minor units of a currency with the given decimals, in proportion to each
// rule's part.
func RuleTaxes(t plugincaps.LineTax, lineTax float64, decimals int) []RuleTax {
	if len(t.Rules) == 0 || lineTax <= 0 {
		return nil
	}
	weights := make([]float64, len(t.Rules))
	for i, r := range t.Rules {
		weights[i] = math.Max(0, r.Tax)
	}
	parts := money.Allocate(money.ToMinor(lineTax, decimals), weights)
	out := make([]RuleTax, 0, len(t.Rules))
	for i, r := range t.Rules {
		if parts[i] != 0 {
			out = append(out, RuleTax{RuleID: r.RuleID, Name: r.Name, Rate: r.Rate, Amount: money.FromMinor(parts[i], decimals)})
		}
	}
	return out
}

// DiscountedNets applies a document discount in minor units to the amounts
// remaining after line discounts. Input order breaks ties for rounding.
func DiscountedNets(amounts []float64, discountMinor int64, decimals int) []float64 {
	shares := money.Allocate(discountMinor, amounts)
	nets := make([]float64, len(amounts))
	for i, amount := range amounts {
		nets[i] = math.Max(0, money.Round(amount-money.FromMinor(shares[i], decimals), decimals))
	}
	return nets
}
