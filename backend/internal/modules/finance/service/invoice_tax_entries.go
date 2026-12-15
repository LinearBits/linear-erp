package service

import (
	"context"
	"fmt"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// invoiceTaxEntity is the tax_entries entity type of an invoice kind: output
// tax on sales invoices and their credit notes, input tax on bills and
// supplier credit notes.
func invoiceTaxEntity(kind invoicekind.Kind) string {
	switch kind {
	case invoicekind.Sales:
		return "invoice"
	case invoicekind.SalesCredit:
		return "credit_note"
	case invoicekind.Purchase:
		return "bill"
	case invoicekind.PurchaseCredit:
		return "bill_credit_note"
	}
	return ""
}

// recordInvoiceTaxEntries records an issued invoice's tax per rule, in base
// currency, in its posting transaction, so tax returns can be filed by rate
// for invoiced sales and bills as for POS sales. A credit note's tax is
// negative.
func (s *DefaultService) recordInvoiceTaxEntries(ctx context.Context, kind invoicekind.Kind, invoiceID string, raw map[string]any, fx documentFX) error {
	entity := invoiceTaxEntity(kind)
	if entity == "" {
		return nil
	}
	var items []invoiceLine
	if err := conv.ToStruct(conv.ExtractItems(raw["items"]), &items); err != nil {
		return fmt.Errorf("read invoice lines: %w", err)
	}
	sign := 1.0
	if kind == invoicekind.SalesCredit || kind == invoicekind.PurchaseCredit {
		sign = -1
	}
	var lines []map[string]any
	var amounts []float64
	for _, item := range items {
		for _, t := range item.Taxes {
			if t.RuleID == "" || t.Amount == 0 {
				continue
			}
			lines = append(lines, map[string]any{"tax_rule_id": t.RuleID, "tax_rate": t.Rate})
			amounts = append(amounts, t.Amount)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	for i, amount := range ruleTaxesInBase(amounts, fx) {
		lines[i]["tax_amount"] = sign * amount
	}
	if err := s.taxCalc.PersistTaxEntriesForOrder(ctx, entity, invoiceID, lines); err != nil {
		return fmt.Errorf("record invoice tax entries: %w", err)
	}
	return nil
}

// ruleTaxesInBase converts per-rule tax amounts to base currency the way the
// ledger does: the total converts once, and is then split across the rules by
// largest remainder, so the entries sum to the journal's tax rather than to
// the sum of separately rounded conversions.
func ruleTaxesInBase(amounts []float64, fx documentFX) []float64 {
	out := make([]float64, len(amounts))
	if !fx.Foreign {
		copy(out, amounts)
		return out
	}
	var sum float64
	weights := make([]float64, len(amounts))
	for i, a := range amounts {
		sum += a
		weights[i] = math.Abs(a)
	}
	// Rules of both signs (or netting to zero) cannot share one total's sign:
	// each converts on its own, as before.
	for _, a := range amounts {
		if sum == 0 || (a < 0) != (sum < 0) {
			for i, a := range amounts {
				out[i] = fx.toBase(a)
			}
			return out
		}
	}
	sum = money.Round(sum, money.Decimals(fx.Currency))
	decimals := money.Decimals(fx.Base)
	parts := money.Allocate(money.ToMinor(math.Abs(fx.toBase(sum)), decimals), weights)
	for i, p := range parts {
		v := money.FromMinor(p, decimals)
		if sum < 0 {
			v = -v
		}
		out[i] = v
	}
	return out
}

// voidInvoiceTaxEntries voids a cancelled invoice's tax entries with its
// journal.
func (s *DefaultService) voidInvoiceTaxEntries(ctx context.Context, kind invoicekind.Kind, invoiceID string) error {
	entity := invoiceTaxEntity(kind)
	if entity == "" {
		return nil
	}
	if err := s.taxCalc.VoidTaxEntriesForEntity(ctx, entity, invoiceID, "invoice cancelled"); err != nil {
		return fmt.Errorf("void invoice tax entries: %w", err)
	}
	return nil
}
