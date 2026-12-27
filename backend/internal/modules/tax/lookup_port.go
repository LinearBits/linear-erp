package tax

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type taxCalculationPortAdapter struct {
	svc types.Service
	// crud reads the company currency of a document that names none.
	crud plugincaps.CRUDPort
}

// NewTaxCalculationPort adapts the tax service to plugincaps.TaxCalculationPort.
func NewTaxCalculationPort(svc types.Service, crud plugincaps.CRUDPort) plugincaps.TaxCalculationPort {
	return &taxCalculationPortAdapter{svc: svc, crud: crud}
}

// documentDecimals are the decimals of the document's currency, the company
// base currency when it names none: every amount is rounded to them.
func (p *taxCalculationPortAdapter) documentDecimals(ctx context.Context, input map[string]any) (int, error) {
	if cur := conv.AsString(input["currency"]); cur != "" {
		return money.Decimals(cur), nil
	}
	return plugincaps.CompanyDecimals(ctx, p.crud, tenant.FromContext(ctx).CompanyID)
}

func (p *taxCalculationPortAdapter) LineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput) ([]plugincaps.LineTax, error) {
	scope := tenant.FromContext(ctx)
	return p.svc.LineTaxes(ctx, scope.TenantID, scope.CompanyID, lines)
}

func (p *taxCalculationPortAdapter) PastLineTaxes(ctx context.Context, lines []plugincaps.LineTaxInput, since, until time.Time) ([]plugincaps.PastLineTaxes, error) {
	scope := tenant.FromContext(ctx)
	return p.svc.PastLineTaxes(ctx, scope.TenantID, scope.CompanyID, lines, since, until)
}

func (p *taxCalculationPortAdapter) TaxRates(ctx context.Context) (plugincaps.TaxRateTable, error) {
	scope := tenant.FromContext(ctx)
	return p.svc.TaxRates(ctx, scope.TenantID, scope.CompanyID)
}

// PersistTaxEntriesForOrder records a document's tax per rule (see the service).
func (p *taxCalculationPortAdapter) PersistTaxEntriesForOrder(ctx context.Context, entityType, entityID string, lines []map[string]any) error {
	return p.svc.PersistTaxEntriesForOrder(ctx, entityType, entityID, lines)
}

// VoidTaxEntriesForEntity voids a document's applied TaxEntry rows (see the service).
func (p *taxCalculationPortAdapter) VoidTaxEntriesForEntity(ctx context.Context, entityType, entityID, reason string) error {
	return p.svc.VoidTaxEntriesForEntity(ctx, entityType, entityID, reason)
}

var _ plugincaps.TaxCalculationPort = (*taxCalculationPortAdapter)(nil)

// EvaluateDocumentLines taxes each item of a document (amount after
// discounts, product_category) with the engine, in the minor units of the
// document currency. Each line carries its per-rule tax in "taxes";
// tax_rule_id/tax_rate only when one rule taxed it. A tax-exempt customer,
// item, or apply_zero_tax override pays nothing. With
// prices_include_tax the amounts include their tax, which is backed out.
func (p *taxCalculationPortAdapter) EvaluateDocumentLines(ctx context.Context, input map[string]any) (map[string]any, error) {
	return p.evaluateLines(ctx, input, "")
}

// documentLine is what the lines and the delivery charge of a document share.
func documentLine(doc map[string]any) plugincaps.LineTaxInput {
	line := plugincaps.LineTaxInput{
		PriceIncludesTax: conv.ToBool(doc["prices_include_tax"]), Channel: strings.TrimSpace(conv.AsString(doc["channel"])),
		CountryCode: strings.TrimSpace(conv.AsString(doc["country_code"])), StateCode: strings.TrimSpace(conv.AsString(doc["state_code"])),
	}
	if line.Channel == "" {
		line.Channel = plugincaps.TaxChannelSales
	}
	return line
}

// evaluateLines is EvaluateDocumentLines, where an item that names no tax
// category has the given one.
func (p *taxCalculationPortAdapter) evaluateLines(ctx context.Context, input map[string]any, category string) (map[string]any, error) {
	decimals, err := p.documentDecimals(ctx, input)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(input)+4)
	for k, v := range input {
		out[k] = v
	}
	exempt := conv.ToBool(input["customer_tax_exempt"]) || conv.ToBool(input["apply_zero_tax"])
	var rawItems []any
	switch value := input["items"].(type) {
	case nil:
	case []any:
		rawItems = value
	case []map[string]any:
		for _, item := range value {
			rawItems = append(rawItems, item)
		}
	default:
		return nil, apperr.Validation("items must be a list")
	}
	type item struct {
		amount   float64
		minor    int64
		category string
		exempt   bool
	}
	var items []item
	var taxInputs []plugincaps.LineTaxInput
	for _, raw := range rawItems {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, apperr.Validation("each item must be an object")
		}
		minor, err := documentMinorUnits(m["amount"], decimals, "item amount")
		if err != nil {
			return nil, err
		}
		it := item{
			amount:   money.FromMinor(minor, decimals),
			minor:    minor,
			category: cmp.Or(conv.AsString(m["product_category"]), category),
			exempt:   exempt || conv.ToBool(m["customer_tax_exempt"]),
		}
		if minor <= 0 {
			continue
		}
		items = append(items, it)
		in := documentLine(input)
		in.Net, in.TaxCategory = it.amount, it.category
		if it.exempt {
			in.TaxCategory = plugincaps.TaxCategoryExempt
		}
		taxInputs = append(taxInputs, in)
	}
	taxes, err := p.LineTaxes(ctx, taxInputs)
	if err != nil {
		// A line silently taxed at zero would under-collect and still be
		// recorded as the document's tax.
		return nil, fmt.Errorf("calculate line tax: %w", err)
	}
	if len(taxes) != len(items) {
		return nil, fmt.Errorf("tax calculation returned %d lines for %d items", len(taxes), len(items))
	}
	lines := make([]map[string]any, 0, len(items))
	var subtotalMinor, lineTaxTotalMinor int64
	for i, it := range items {
		lineTaxMinor, err := documentMinorUnits(taxes[i].Tax, decimals, "calculated line tax")
		if err != nil || lineTaxMinor < 0 {
			return nil, apperr.Validation("calculated line tax exceeds the supported range")
		}
		lineTax := money.FromMinor(lineTaxMinor, decimals)
		rules := make([]map[string]any, 0, len(taxes[i].Rules))
		var bookedMinor int64
		for j, r := range taxes[i].Rules {
			amountMinor, err := documentMinorUnits(r.Tax, decimals, "calculated rule tax")
			if err != nil {
				return nil, err
			}
			if amountMinor < 0 {
				return nil, apperr.Validation("calculated rule tax must not be negative")
			}
			if j == len(taxes[i].Rules)-1 {
				amountMinor = lineTaxMinor - bookedMinor
			}
			if amountMinor < 0 || bookedMinor > math.MaxInt64-amountMinor {
				return nil, apperr.Validation("calculated rule tax exceeds the line tax")
			}
			bookedMinor += amountMinor
			rules = append(rules, map[string]any{"tax_rule_id": r.RuleID, "tax_rate": r.Rate, "tax_amount": money.FromMinor(amountMinor, decimals)})
		}
		line := map[string]any{
			"amount":           it.amount,
			"product_category": it.category,
			"tax_amount":       lineTax,
			"taxes":            rules,
		}
		if len(taxes[i].Rules) == 1 {
			line["tax_rule_id"] = taxes[i].Rules[0].RuleID
			line["tax_rate"] = taxes[i].Rules[0].Rate
		}
		if it.minor > math.MaxInt64-subtotalMinor || lineTaxMinor > math.MaxInt64-lineTaxTotalMinor {
			return nil, apperr.Validation("document amount exceeds the supported range")
		}
		subtotalMinor += it.minor
		lineTaxTotalMinor += lineTaxMinor
		lines = append(lines, line)
	}
	out["lines"] = lines
	out["subtotal"] = money.FromMinor(subtotalMinor, decimals)
	out["line_tax_total"] = money.FromMinor(lineTaxTotalMinor, decimals)
	var shippingMinor int64
	if raw := out["shipping_amount"]; raw != nil {
		shippingMinor, err = documentMinorUnits(raw, decimals, "shipping amount")
		if err != nil {
			return nil, err
		}
	}
	out["shipping_amount"] = money.FromMinor(shippingMinor, decimals)
	if raw := out["shipping_tax_rate"]; raw != nil {
		rate, err := documentShippingRate(raw)
		if err != nil {
			return nil, err
		}
		out["shipping_tax_rate"] = rate
	}
	if conv.AsString(out["document_type"]) == "" {
		out["document_type"] = "invoice"
	}
	return out, nil
}

func documentMinorUnits(value any, decimals int, label string) (int64, error) {
	amount, ok := conv.AsFloat64(value)
	if !ok {
		return 0, apperr.Validation(label + " must be a finite number")
	}
	if amount < 0 {
		return 0, apperr.Validation(label + " must be non-negative")
	}
	minor, ok := money.ToMinorChecked(amount, decimals)
	if !ok {
		return 0, apperr.Validation(label + " exceeds the supported range")
	}
	return minor, nil
}

func documentShippingRate(value any) (float64, error) {
	if value == nil {
		return 0, nil
	}
	rate, ok := conv.AsFloat64(value)
	if !ok || rate < 0 || rate > 100 {
		return 0, apperr.Validation("shipping tax rate must be between 0 and 100")
	}
	return rate, nil
}

// FinalizeDocumentTax evaluates the document and, when the caller names the
// document (entity_type + entity_id), records its tax per rule through ctx so
// the entries commit or roll back with the caller's transaction. A document
// finalized at zero tax (apply_zero_tax) records nothing.
//
// A tax.determine_rate rule of the company's own decides on each line by its
// category, and on the delivery charge apart from the goods. The platform's
// example decides on the document as a whole.
func (p *taxCalculationPortAdapter) FinalizeDocumentTax(ctx context.Context, input map[string]any) (map[string]any, error) {
	policy := taxservice.EvaluateTaxDetermineRate(
		ctx,
		conv.AsString(input["country_code"]),
		conv.AsString(input["state_code"]),
		conv.AsString(input["channel"]),
		conv.AsString(input["product_category"]),
		conv.ToBool(input["customer_tax_exempt"]),
		conv.ToFloat64(input["shipping_amount"]) > 0,
	)
	category := ""
	if policy.Own {
		category = conv.AsString(input["product_category"])
	}
	evaluated, err := p.evaluateLines(ctx, input, category)
	if err != nil {
		return nil, err
	}
	decimals, err := p.documentDecimals(ctx, input)
	if err != nil {
		return nil, err
	}
	if policy.Own {
		if err := p.taxShipping(ctx, evaluated, category); err != nil {
			return nil, err
		}
	} else if policy.UsedLogic {
		if policy.ApplyZeroTax {
			evaluated["apply_zero_tax"] = true
			evaluated["shipping_taxable"] = false
		} else if !policy.TaxableShipping {
			evaluated["shipping_taxable"] = false
		}
		if policy.HasRateOverride && conv.ToBool(evaluated["shipping_taxable"]) {
			evaluated["shipping_tax_rate"] = policy.RateOverridePct
		}
	}
	if conv.ToBool(evaluated["apply_zero_tax"]) {
		clearLineTaxes(evaluated)
	}
	result, err := finalizeDocumentTaxOutput(evaluated, decimals)
	if err != nil {
		return nil, err
	}
	entityType := conv.AsString(input["entity_type"])
	entityID := conv.AsString(input["entity_id"])
	if entityType == "" || entityID == "" || conv.ToBool(evaluated["apply_zero_tax"]) {
		return result, nil
	}
	lines, _ := evaluated["lines"].([]map[string]any)
	var ruleLines []map[string]any
	for _, line := range lines {
		taxes, _ := line["taxes"].([]map[string]any)
		ruleLines = append(ruleLines, taxes...)
	}
	if shipTax := conv.ToFloat64(result["shipping_tax"]); shipTax > 0 {
		if shipRuleID := strings.TrimSpace(conv.AsString(evaluated["shipping_tax_rule_id"])); shipRuleID != "" {
			ruleLines = append(ruleLines, map[string]any{
				"tax_rule_id": shipRuleID,
				"tax_amount":  shipTax,
				"tax_rate":    conv.ToFloat64(evaluated["shipping_tax_rate"]),
			})
		}
	}
	if err := p.PersistTaxEntriesForOrder(ctx, entityType, entityID, ruleLines); err != nil {
		return nil, fmt.Errorf("persist tax entries: %w", err)
	}
	return result, nil
}

// taxShipping taxes a document's delivery charge at the rate the company's own
// tax.determine_rate rule sets for it, else at the document's own, else at the
// tax zone's. A document that says its delivery is not taxed is believed.
func (p *taxCalculationPortAdapter) taxShipping(ctx context.Context, doc map[string]any, category string) error {
	amount := conv.ToFloat64(doc["shipping_amount"])
	if amount <= 0 || doc["shipping_taxable"] != nil && !conv.ToBool(doc["shipping_taxable"]) {
		return nil
	}
	line := documentLine(doc)
	line.Net, line.TaxCategory, line.Shipping = amount, category, true
	if conv.ToBool(doc["customer_tax_exempt"]) || conv.ToBool(doc["apply_zero_tax"]) {
		line.TaxCategory = plugincaps.TaxCategoryExempt
	}
	if stated, ok := conv.AsFloat64(doc["shipping_tax_rate"]); ok {
		line.TaxRate = &stated
	}
	taxes, err := p.LineTaxes(ctx, []plugincaps.LineTaxInput{line})
	if err != nil {
		return fmt.Errorf("calculate shipping tax: %w", err)
	}
	if len(taxes) != 1 {
		return fmt.Errorf("tax calculation returned %d lines for the delivery charge", len(taxes))
	}
	doc["shipping_taxable"], doc["shipping_tax_rate"] = taxes[0].Rate > 0, taxes[0].Rate
	if len(taxes[0].Rules) == 1 && conv.AsString(doc["shipping_tax_rule_id"]) == "" {
		doc["shipping_tax_rule_id"] = taxes[0].Rules[0].RuleID
	}
	return nil
}

// clearLineTaxes takes the tax off the lines of a document that ends at none.
func clearLineTaxes(doc map[string]any) {
	lines, _ := doc["lines"].([]map[string]any)
	for _, line := range lines {
		line["tax_amount"], line["taxes"] = 0.0, []map[string]any{}
		delete(line, "tax_rule_id")
		delete(line, "tax_rate")
	}
}

// finalizeDocumentTaxOutput totals an evaluated document in the minor units
// of its currency (decimals). Line tax is inside the subtotal when prices
// include tax; shipping tax uses the same inclusive base when they do.
func finalizeDocumentTaxOutput(doc map[string]any, decimals int) (map[string]any, error) {
	subtotal, err := documentMinorUnits(doc["subtotal"], decimals, "subtotal")
	if err != nil {
		return nil, err
	}
	lineTaxTotal, err := documentMinorUnits(doc["line_tax_total"], decimals, "line tax total")
	if err != nil {
		return nil, err
	}
	shippingAmount, err := documentMinorUnits(doc["shipping_amount"], decimals, "shipping amount")
	if err != nil {
		return nil, err
	}
	shippingRate, err := documentShippingRate(doc["shipping_tax_rate"])
	if err != nil {
		return nil, err
	}
	var shippingTax int64
	if conv.ToBool(doc["apply_zero_tax"]) {
		lineTaxTotal = 0
	} else if conv.ToBool(doc["shipping_taxable"]) && shippingAmount > 0 && shippingRate > 0 {
		base := 100.0
		if conv.ToBool(doc["prices_include_tax"]) {
			base += shippingRate
		}
		shippingTax, err = documentMinorUnits(money.FromMinor(shippingAmount, decimals)*shippingRate/base, decimals, "shipping tax")
		if err != nil {
			return nil, err
		}
	}
	taxTotal, err := addDocumentMinor(lineTaxTotal, shippingTax)
	if err != nil {
		return nil, err
	}
	added := taxTotal
	if conv.ToBool(doc["prices_include_tax"]) {
		// Line amounts and shipping already include tax; do not add it again.
		added = 0
	}
	grandTotal, err := addDocumentMinor(subtotal, shippingAmount)
	if err != nil {
		return nil, err
	}
	grandTotal, err = addDocumentMinor(grandTotal, added)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"subtotal":       money.FromMinor(subtotal, decimals),
		"line_tax_total": money.FromMinor(lineTaxTotal, decimals),
		"shipping_tax":   money.FromMinor(shippingTax, decimals),
		"tax_total":      money.FromMinor(taxTotal, decimals),
		"grand_total":    money.FromMinor(grandTotal, decimals),
		"lines":          doc["lines"],
		"document_type":  doc["document_type"],
	}, nil
}

func addDocumentMinor(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, apperr.Validation("document total exceeds the supported range")
	}
	return a + b, nil
}
