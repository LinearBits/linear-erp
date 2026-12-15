package service

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// buildSaleTaxBreakdown is the sale's booked tax per component, stored on the
// sale and its invoice under raw_payload "tax_breakdown": one entry per tax
// rule that levied it, and one per rate for tax no rule levied (a product's
// own rate that matches no rule), named after the rule. Nil for an untaxed sale.
func buildSaleTaxBreakdown(items []types.ProcessSaleItem, decimals int) json.RawMessage {
	var out []plugincaps.TaxBreakdownItem
	index := map[string]int{}
	add := func(key, ruleID, name string, rate, amount float64) {
		if amount == 0 {
			return
		}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			if name == "" {
				name = "Tax " + strconv.FormatFloat(rate, 'f', -1, 64) + "%"
			}
			out = append(out, plugincaps.TaxBreakdownItem{TaxID: ruleID, TaxName: name, Rate: rate})
		}
		out[i].Amount = money.Round(out[i].Amount+amount, decimals)
	}
	for _, item := range items {
		rest := item.TaxTotal.InexactFloat64()
		for _, t := range item.Taxes {
			add("rule:"+t.RuleID, t.RuleID, t.Name, t.Rate, t.Amount)
			rest -= t.Amount
		}
		if rest = money.Round(rest, decimals); rest != 0 {
			add(fmt.Sprintf("rate:%g", item.TaxRate), "", "", item.TaxRate, rest)
		}
	}
	if len(out) == 0 {
		return nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		logging.InfraEvent(
			logging.RootContext("sales.service", "build_sale_tax_breakdown"),
			slog.LevelWarn,
			"sales.tax_breakdown.marshal_failed",
			logging.ErrorAttr(err),
		)
		return nil
	}
	return raw
}
