package service

import (
	"context"
	"math"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TaxEntry rows are written through the transaction context of the sale, void
// or return that produced them, so they commit or roll back with it.

// persistSaleTaxEntries records the sale's tax per rule, from the split
// reconcileSaleTotals put on each line (a product's own rate backed by no rule
// is left unattributed).
func (s *DefaultService) persistSaleTaxEntries(ctx context.Context, saleID string, items []types.ProcessSaleItem) error {
	var lines []map[string]any
	for _, item := range items {
		for _, t := range item.Taxes {
			lines = append(lines, map[string]any{"tax_rule_id": t.RuleID, "tax_amount": t.Amount, "tax_rate": t.Rate})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return s.taxCalc.PersistTaxEntriesForOrder(ctx, "sale", saleID, lines)
}

func (s *DefaultService) voidSaleTaxEntries(ctx context.Context, saleID, reason string) error {
	return s.taxCalc.VoidTaxEntriesForEntity(ctx, "sale", saleID, reason)
}

// persistReturnTaxEntries records the tax a return gave back as negative
// TaxEntry rows (entity "return") per original sale rule.
func (s *DefaultService) persistReturnTaxEntries(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	ret map[string]any,
	priorReturns []map[string]any,
	refundedTax float64,
) error {
	if refundedTax <= 0 {
		return nil
	}
	sales, _, err := repo.List(ctx, "Sale", map[string]any{
		"id":         crud.Stringify(ret["sale_id"]),
		"tenant_id":  tenantID,
		"company_id": companyID,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(sales) == 0 {
		return apperr.NotFound("sale", crud.Stringify(ret["sale_id"]))
	}
	prior := make([]any, 0, len(priorReturns))
	for _, earlier := range priorReturns {
		prior = append(prior, earlier["items"])
	}
	lines, err := returnTaxEntryLines(sales[0]["items"], ret["items"], prior, refundedTax, money.Decimals(crud.Stringify(sales[0]["currency"])))
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}
	return s.taxCalc.PersistTaxEntriesForOrder(ctx, "return", crud.Stringify(ret["id"]), lines)
}

// returnTaxEntryLines attributes the tax a return refunded to the rules of the
// sale lines it returns. Each returned quantity is matched to sale lines of the
// same product (and variant, when named), capped per line; the return line's
// tax is spread over them by quantity and split by each sale line's rule
// shares. Rule entries are bounded by refundedTax (the tax the return journal
// reverses); the share of sale lines without rules is not booked against any
// rule. Units earlier returns took back (priorReturnItems, each a return's
// items) fill the sale lines first, as the return validation and the sale's
// returned quantities do. Amounts are negative, rounded to the sale currency's
// minor units.
func returnTaxEntryLines(saleItems, returnItems any, priorReturnItems []any, refundedTax float64, decimals int) ([]map[string]any, error) {
	if _, valid := conv.AsFloat64(refundedTax); !valid || refundedTax < 0 {
		return nil, apperr.Validation("refunded tax must be finite and nonnegative")
	}
	if refundedTax == 0 {
		return nil, nil
	}
	type saleLine struct {
		productID, variantID string
		quantity, tax, room  float64
		taxes                []types.SaleLineTax
	}
	var sold []*saleLine
	saleRows := conv.ExtractItems(saleItems)
	if len(saleRows) == 0 {
		return nil, apperr.Validation("sale has no items to attribute returned tax")
	}
	for _, raw := range saleRows {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			return nil, apperr.Validation("sale has an invalid item")
		}
		qty, valid := conv.AsFloat64(m["quantity"])
		if !valid || qty <= 0 {
			return nil, apperr.Validation("sale item quantity must be finite and positive")
		}
		taxTotal, err := storedTaxNumber(m["tax_total"], "sale item tax_total")
		if err != nil {
			return nil, err
		}
		line := &saleLine{
			productID: crud.Stringify(m["product_id"]),
			variantID: crud.Stringify(m["variant_id"]),
			quantity:  qty,
			tax:       math.Abs(taxTotal),
			room:      qty,
		}
		for _, t := range conv.ExtractItems(m["taxes"]) {
			tm, ok := t.(map[string]any)
			if !ok || tm == nil {
				return nil, apperr.Validation("sale has an invalid tax rule item")
			}
			rate, err := storedTaxNumber(tm["tax_rate"], "sale tax rule rate")
			if err != nil {
				return nil, err
			}
			amount, err := storedTaxNumber(tm["tax_amount"], "sale tax rule amount")
			if err != nil {
				return nil, err
			}
			line.taxes = append(line.taxes, types.SaleLineTax{
				RuleID: crud.Stringify(tm["tax_rule_id"]), Rate: rate, Amount: amount,
			})
		}
		sold = append(sold, line)
	}

	for _, items := range priorReturnItems {
		for _, raw := range conv.ExtractItems(items) {
			item, ok := raw.(map[string]any)
			if !ok || item == nil {
				continue
			}
			productID, variantID := crud.Stringify(item["product_id"]), crud.Stringify(item["variant_id"])
			qty, _ := conv.AsFloat64(item["quantity_returned"])
			for _, line := range sold {
				if qty <= 0 {
					break
				}
				if line.productID != productID || line.room <= 0 || (variantID != "" && line.variantID != variantID) {
					continue
				}
				take := math.Min(line.room, qty)
				line.room -= take
				qty -= take
			}
		}
	}

	var total, attributed float64
	perRule := map[string]float64{}
	rates := map[string]float64{}
	var order []string
	returnRows := conv.ExtractItems(returnItems)
	if len(returnRows) == 0 {
		return nil, apperr.Validation("return has no items to attribute refunded tax")
	}
	for _, raw := range returnRows {
		item, ok := raw.(map[string]any)
		if !ok || item == nil {
			return nil, apperr.Validation("return has an invalid item")
		}
		productID := crud.Stringify(item["product_id"])
		variantID := crud.Stringify(item["variant_id"])
		qty, valid := conv.AsFloat64(item["quantity_returned"])
		if !valid || qty <= 0 {
			return nil, apperr.Validation("return item quantity must be finite and positive")
		}
		lineTax, err := storedTaxNumber(item["tax"], "return item tax")
		if err != nil {
			return nil, err
		}
		lineTax = math.Abs(lineTax)
		returned := qty
		for _, line := range sold {
			if qty <= 0 {
				break
			}
			if line.productID != productID || line.room <= 0 {
				continue
			}
			if variantID != "" && line.variantID != variantID {
				continue
			}
			take := math.Min(line.room, qty)
			line.room -= take
			qty -= take
			share := lineTax * take / returned
			total += share
			if share == 0 || line.tax <= 0 {
				continue
			}
			for _, t := range line.taxes {
				if t.RuleID == "" || t.Amount <= 0 {
					continue
				}
				if _, seen := perRule[t.RuleID]; !seen {
					order = append(order, t.RuleID)
					rates[t.RuleID] = t.Rate
				}
				part := share * t.Amount / line.tax
				perRule[t.RuleID] += part
				attributed += part
			}
		}
	}
	if _, valid := conv.AsFloat64(total); !valid {
		return nil, apperr.Validation("returned tax attribution exceeds the supported range")
	}
	if _, valid := conv.AsFloat64(attributed); !valid {
		return nil, apperr.Validation("returned tax rule shares exceed the supported range")
	}
	if total <= 0 || attributed <= 0 || len(order) == 0 {
		return nil, nil
	}

	// Rule shares may exceed a line's rounded tax total; never book more than
	// the tax reversed by the return journal.
	bookableRaw := refundedTax * math.Min(attributed/total, 1)
	if _, valid := conv.AsFloat64(bookableRaw); !valid {
		return nil, apperr.Validation("returned tax amount exceeds the supported range")
	}
	bookable := money.Round(bookableRaw, decimals)
	lines := make([]map[string]any, 0, len(order))
	var booked float64
	for i, ruleID := range order {
		amount := money.Round(bookable*(perRule[ruleID]/attributed), decimals)
		remaining := money.Round(bookable-booked, decimals)
		if i == len(order)-1 || amount > remaining {
			amount = remaining
		}
		booked += amount
		if amount == 0 {
			continue
		}
		lines = append(lines, map[string]any{
			"tax_rule_id": ruleID,
			"tax_amount":  -amount,
			"tax_rate":    rates[ruleID],
		})
	}
	return lines, nil
}

func storedTaxNumber(raw any, label string) (float64, error) {
	if raw == nil {
		return 0, nil
	}
	amount, valid := conv.AsFloat64(raw)
	if !valid {
		return 0, apperr.Validation(label + " must be finite")
	}
	return amount, nil
}
