package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// inventoryAdjustmentAccount is the expense account stock adjustments, write-
// offs and count variances are booked against. Finance adds the template
// account (5200 Inventory Adjustments) to a chart that has none.
const inventoryAdjustmentAccount = "inventory_adjustment"

// costStockLines sets each line's unit cost to the product's current average
// cost (the variant's for a variant line, falling back to the product's), the
// cost an adjustment moves stock at.
func (s *DefaultService) costStockLines(ctx context.Context, lines []types.StockUpdateItem) error {
	for i := range lines {
		cost, err := s.averageUnitCost(ctx, lines[i].ProductID, lines[i].VariantID)
		if err != nil {
			return err
		}
		lines[i].UnitCost = cost
	}
	return nil
}

func (s *DefaultService) averageUnitCost(ctx context.Context, productID, variantID string) (float64, error) {
	item := stockItem{productID, variantID}
	rows, err := s.stockItemRows(ctx, []stockItem{item})
	if err != nil {
		return 0, err
	}
	return rows.averageUnitCost(item)
}

// stockItemRows are the product and variant rows of stock items.
type stockItemRows map[plugincaps.EntityRef]map[string]any

func (rows stockItemRows) product(id string) map[string]any {
	return rows[plugincaps.EntityRef{Entity: "Product", ID: id}]
}

func (rows stockItemRows) variant(id string) map[string]any {
	return rows[plugincaps.EntityRef{Entity: "ProductVariant", ID: id}]
}

func (s *DefaultService) stockItemRows(ctx context.Context, items []stockItem) (stockItemRows, error) {
	refs := make([]plugincaps.EntityRef, 0, 2*len(items))
	for _, item := range items {
		refs = append(refs,
			plugincaps.EntityRef{Entity: "ProductVariant", ID: item.variantID},
			plugincaps.EntityRef{Entity: "Product", ID: item.productID})
	}
	rows, err := plugincaps.GetEach(ctx, s.Repo(), refs)
	if err != nil {
		return nil, fmt.Errorf("load stock items: %w", err)
	}
	return rows, nil
}

// averageUnitCost is the item's stored cost: the variant's own, else the
// product's, else 0.
func (rows stockItemRows) averageUnitCost(item stockItem) (float64, error) {
	for _, row := range []map[string]any{rows.variant(item.variantID), rows.product(item.productID)} {
		cost, present, err := storedAverageCost(row["cost_price"])
		if err != nil {
			return 0, err
		}
		if present {
			return cost, nil
		}
	}
	return 0, nil
}

// openingStockAdjustmentType is the adjustment type of a product's opening
// stock: it is booked against opening balance equity, not as an adjustment.
const openingStockAdjustmentType = "opening"

// adjustmentCounterAccount is the account an adjustment's value is booked
// against.
func adjustmentCounterAccount(adjustmentType string) string {
	switch strings.ToLower(strings.TrimSpace(adjustmentType)) {
	case openingStockAdjustmentType:
		return plugincaps.OpeningBalanceEquityAccount
	case supplierReturnAdjustmentType:
		return supplierReturnAccount
	}
	return inventoryAdjustmentAccount
}

// supplierReturnAdjustmentType is goods sent back to the supplier. Their cost
// goes to the account the supplier's credit note credits (general expenses),
// so the return and the credit note together take the goods off the books and
// the debt off accounts payable; a price difference stays in that account.
const (
	supplierReturnAdjustmentType = "supplier_return"
	supplierReturnAccount        = "general_expense"
)

// adjustmentJournalLines books costed stock deltas: stock gained is debited to
// each product's inventory account, stock lost credited, and the net goes to
// the counter account (a debit for a net loss). Values round to the base
// currency's decimals.
func adjustmentJournalLines(lines []types.StockUpdateItem, accounts map[string]string, counter, desc string, decimals int) []plugincaps.JournalLine {
	var gains, losses []plugincaps.ProductValue
	var gained, lost float64
	for _, l := range lines {
		value := math.Abs(l.QuantityChange) * l.UnitCost
		if value <= 0 {
			continue
		}
		pv := plugincaps.ProductValue{ProductID: l.ProductID, Value: value}
		if l.QuantityChange > 0 {
			gains, gained = append(gains, pv), gained+value
		} else {
			losses, lost = append(losses, pv), lost+value
		}
	}
	gained, lost = money.Round(gained, decimals), money.Round(lost, decimals)
	out := plugincaps.InventoryJournalLines(gains, accounts, gained, decimals, true, desc)
	out = append(out, plugincaps.InventoryJournalLines(losses, accounts, lost, decimals, false, desc)...)
	switch net := money.Round(gained-lost, decimals); {
	case net > 0:
		out = append(out, plugincaps.JournalLine{AccountID: counter, Credit: net, Description: desc})
	case net < 0:
		out = append(out, plugincaps.JournalLine{AccountID: counter, Debit: -net, Description: desc})
	}
	return out
}

// Opening equity carries the historical cost. Any difference between that cost and
// the change in stock valued at the stored four-decimal average is an inventory adjustment.
func openingStockJournalLines(line types.StockUpdateItem, account, desc string, valueChange float64, decimals int) []plugincaps.JournalLine {
	historical := money.Round(line.QuantityChange*line.UnitCost, decimals)
	change := money.Round(valueChange, decimals)
	var out []plugincaps.JournalLine
	add := func(account, description string, debit float64) {
		if debit != 0 {
			out = append(out, plugincaps.JournalLine{AccountID: account, Description: description,
				Debit: math.Max(debit, 0), Credit: math.Max(-debit, 0)})
		}
	}
	add(account, desc, change)
	add(plugincaps.OpeningBalanceEquityAccount, desc, -historical)
	add(inventoryAdjustmentAccount, "Opening stock valuation rounding", money.Round(historical-change, decimals))
	return out
}

// postStockAdjustmentJournal posts the ledger side of costed stock
// adjustment lines (see movedStockLines) against counter in the caller's
// transaction, once per dedupeKey. Without the finance plugin nothing is
// posted.
func (s *DefaultService) postStockAdjustmentJournal(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	dedupeKey, referenceType, referenceID, counter, desc string,
	lines []types.StockUpdateItem, valuationChanges map[string]float64,
) error {
	if s.finance == nil || len(lines) == 0 {
		return nil
	}
	ids := make([]string, 0, len(lines))
	warehouses := make([]string, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.ProductID)
		warehouses = append(warehouses, l.WarehouseID)
	}
	repo := s.deps.CRUD
	accounts, err := plugincaps.InventoryAccounts(ctx, repo, resolved.TenantID, resolved.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify adjusted products: %w", err)
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, repo, resolved.CompanyID)
	if err != nil {
		return err
	}
	var journal []plugincaps.JournalLine
	if counter == plugincaps.OpeningBalanceEquityAccount {
		line := lines[0]
		delta, found := valuationChanges[line.ProductID]
		if len(lines) != 1 || !found {
			return fmt.Errorf("opening stock requires the valuation change for its product")
		}
		journal = openingStockJournalLines(line, accounts[line.ProductID], desc, delta, decimals)
	} else {
		journal = adjustmentJournalLines(lines, accounts, counter, desc, decimals)
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, s.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:     resolved.CompanyID,
		Description:   desc,
		DedupeKey:     dedupeKey,
		ReferenceType: referenceType,
		ReferenceID:   referenceID,
		Lines:         journal,
		CostSource:    plugincaps.CostSource{WarehouseID: plugincaps.OneWarehouse(warehouses...)},
	})
	return err
}
