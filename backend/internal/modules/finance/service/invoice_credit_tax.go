package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// carriedTax is the tax a credited invoice line charged: a credit note
// line that names the line it credits gives back tax at that rate and split
// over the same rules, whatever the product's rate or the party's
// tax treatment is now, so crediting an invoice in full reverses exactly the tax
// it charged.
type carriedTax struct {
	rate  float64
	rules []docpricing.RuleTax
}

// on is the tax on a credit note line's net at the carried rate.
func (c carriedTax) on(net float64, pricesIncludeTax bool) plugincaps.LineTax {
	if !(c.rate > 0) || !(net > 0) {
		return plugincaps.LineTax{}
	}
	base := 100.0
	if pricesIncludeTax {
		base += c.rate
	}
	tax := net * c.rate / base
	out := plugincaps.LineTax{Tax: tax, Rate: c.rate}
	var weight float64
	for _, r := range c.rules {
		weight += math.Max(0, r.Amount)
	}
	for _, r := range c.rules {
		if weight > 0 && r.Amount > 0 {
			out.Rules = append(out.Rules, plugincaps.LineTaxRule{RuleID: r.RuleID, Name: r.Name, Rate: r.Rate, Tax: tax * r.Amount / weight})
		}
	}
	return out
}

// carriedTaxOf is what an invoice line charged, as a rate: the one it was
// priced at, or its rules' rates when they add up to what it charged, else the
// rate its amounts show when nothing else (a header discount) moved its tax
// base. ok is false when the rate cannot be told, and the tax engine prices the
// credit instead.
func carriedTaxOf(line invoiceLine, invoiceDiscount float64) (carriedTax, bool) {
	if !(line.TaxAmount > 0) {
		return carriedTax{}, true
	}
	if !(line.Subtotal > 0) {
		return carriedTax{}, false
	}
	shown := 100 * line.TaxAmount / line.Subtotal
	// A tax levied on another comes to more than the rates added up.
	nominal := line.ChargedRate
	if nominal == 0 {
		for _, r := range line.Taxes {
			nominal += r.Rate
		}
	}
	switch {
	case nominal > 0 && (invoiceDiscount > 0 || math.Abs(nominal-shown) <= 0.05):
		return carriedTax{rate: math.Round(nominal*1e6) / 1e6, rules: line.Taxes}, true
	case invoiceDiscount <= 0:
		return carriedTax{rate: math.Round(shown*1e4) / 1e4, rules: line.Taxes}, true
	}
	return carriedTax{}, false
}

// creditedLineTaxes is the carried tax of each credit note line that names a
// line of the invoice it credits (nil where the tax engine prices it), or nil
// when no line names one.
func (s *DefaultService) creditedLineTaxes(ctx context.Context, tenantID, companyID string, doc map[string]any, lines []invoiceLine) ([]*carriedTax, error) {
	creditedID := strings.TrimSpace(conv.AsString(doc["credited_invoice_id"]))
	if creditedID == "" {
		return nil, nil
	}
	named := false
	for _, l := range lines {
		named = named || l.CreditLine != nil
	}
	if !named {
		return nil, nil
	}
	rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
		"id": creditedID, "tenant_id": tenantID, "company_id": companyID,
		"__fields": []string{"id", "items", "discount"}, "__skip_total": true,
	}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var original []invoiceLine
	if items := conv.ExtractItems(rows[0]["items"]); items == nil || conv.ToStruct(items, &original) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil, nil
	}
	discount := conv.ToFloat64(rows[0]["discount"])
	out := make([]*carriedTax, len(lines))
	found := false
	for i, l := range lines {
		if l.CreditLine == nil || *l.CreditLine < 0 || *l.CreditLine >= len(original) {
			continue
		}
		if c, ok := carriedTaxOf(original[*l.CreditLine], discount); ok {
			out[i] = &c
			found = true
		}
	}
	if !found {
		return nil, nil
	}
	return out, nil
}

// carriedTaxer taxes credit note lines that carry their invoice line's tax at
// that tax, and the others with the tax engine (no tax for an exempt
// customer).
func carriedTaxer(engine docpricing.Taxer, carried []*carriedTax, exempt bool) docpricing.Taxer {
	return func(ctx context.Context, lines []docpricing.Line, nets []float64, pricesIncludeTax bool) ([]plugincaps.LineTax, error) {
		out := make([]plugincaps.LineTax, len(lines))
		var rest []int
		for i := range lines {
			if i < len(carried) && carried[i] != nil {
				out[i] = carried[i].on(nets[i], pricesIncludeTax)
				continue
			}
			rest = append(rest, i)
		}
		if len(rest) == 0 || exempt {
			return out, nil
		}
		restLines := make([]docpricing.Line, len(rest))
		restNets := make([]float64, len(rest))
		for j, i := range rest {
			restLines[j], restNets[j] = lines[i], nets[i]
		}
		taxes, err := engine(ctx, restLines, restNets, pricesIncludeTax)
		if err != nil {
			return nil, err
		}
		for j, i := range rest {
			if j < len(taxes) {
				out[i] = taxes[j]
			}
		}
		return out, nil
	}
}
