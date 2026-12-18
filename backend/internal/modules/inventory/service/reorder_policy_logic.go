package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const inventoryReorderPolicyLogicKey = "inventory.reorder.policy"

// reorderDecision is what the company's inventory.reorder.policy rule says
// about an item whose stock went down: the level at or below which it is
// low, whether crossing it raises stock.low, and what a reorder should ask
// for. Without a published rule it is the item's own level and nothing else.
type reorderDecision struct {
	level             float64
	reorder           bool
	suggestedQuantity float64
	priority          string
}

// reorderPolicy asks the rule about the item (a variant, or a product without
// variants) now at onHand over every warehouse, whose own level is itemLevel
// (0: none). The decision is recorded on the collector of ctx
// (logicinvoke.WithDecisions) like any other rule's.
func reorderPolicy(ctx context.Context, product, variant map[string]any, productID, variantID, warehouseID string, onHand, itemLevel float64) reorderDecision {
	d := reorderDecision{level: itemLevel, reorder: true}
	reorderQty := conv.ToFloat64(variant["reorder_quantity"])
	if reorderQty <= 0 {
		reorderQty = conv.ToFloat64(product["reorder_quantity"])
	}
	// Without a rule (or one that suggests nothing), the item's own reorder
	// quantity is what to order: the low-stock workflow tells staff.
	if reorderQty > 0 {
		d.suggestedQuantity = money.Round(reorderQty, money.MaxDecimals)
	}
	unitCost := productfields.UnitCost(variant)
	if unitCost <= 0 {
		unitCost = productfields.UnitCost(product)
	}
	sku := strings.TrimSpace(conv.AsString(variant["sku"]))
	if sku == "" {
		sku = strings.TrimSpace(conv.AsString(product["sku"]))
	}
	r, ok := logicinvoke.ResolveOptional(ctx, inventoryReorderPolicyLogicKey, map[string]any{
		"product_id":       productID,
		"variant_id":       variantID,
		"sku":              sku,
		"warehouse_id":     warehouseID,
		"on_hand":          onHand,
		"reorder_point":    itemLevel,
		"reorder_quantity": max(reorderQty, 0),
		"max_stock_level":  max(conv.ToFloat64(product["max_stock_level"]), 0),
		"lead_time_days":   max(conv.ToFloat64(product["lead_time_days"]), 0),
		"unit_cost":        max(unitCost, 0),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return d
	}
	if level, found := logicinvoke.FloatOutput(r.Output, "low_stock_level"); found && level > 0 {
		d.level = level
	}
	if b, found := logicinvoke.BoolOutput(r.Output, "reorder"); found {
		d.reorder = b
	}
	if qty, found := logicinvoke.FloatOutput(r.Output, "suggested_quantity"); found && qty > 0 {
		d.suggestedQuantity = money.Round(qty, money.MaxDecimals)
	}
	d.priority = strings.TrimSpace(crud.Stringify(r.Output["priority"]))
	return d
}

// storeStockLevelDecisions records on the stock row the move left (the one
// the stock.low event names) the rules that decided it
// (raw_payload.logic_applied); nothing when none did or the row is unknown.
func (s *DefaultService) storeStockLevelDecisions(ctx context.Context, tenantID, companyID, productID, variantID, warehouseID string, decisions *logicinvoke.Decisions) error {
	if len(decisions.List()) == 0 || warehouseID == "" {
		return nil
	}
	filters := map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "product_id": productID, "warehouse_id": warehouseID,
	}
	if variantID != "" {
		filters["product_variant_id"] = variantID
	}
	rows, _, err := s.Repo().List(ctx, "StockLevel", filters, 10, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if crud.Stringify(row["product_variant_id"]) != variantID {
			continue
		}
		raw, ok := logicinvoke.PayloadWithDecisions(row["raw_payload"], decisions.List())
		if !ok {
			return nil
		}
		_, err := s.Repo().Update(ctx, "StockLevel", crud.Stringify(row["id"]), map[string]any{"raw_payload": raw})
		return err
	}
	return nil
}
