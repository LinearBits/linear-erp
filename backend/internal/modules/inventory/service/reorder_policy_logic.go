package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const inventoryReorderPolicyLogicKey = "inventory.reorder.policy"

// reorderFacts are the figures inventory.reorder.policy decides on.
type reorderFacts struct {
	productID, variantID, sku string
	// warehouseID is the warehouse the figures are of or the stock left.
	warehouseID string
	// atWarehouse: the figures are that warehouse's, which has a level of its
	// own, and warehouseMax is its own maximum (0: none).
	atWarehouse                                            bool
	warehouseMax                                           float64
	onHand, reorderPoint                                   float64
	reorderQuantity, maxStockLevel, leadTimeDays, unitCost float64
}

// decide asks the rule about the item: the level at or below which it is low,
// whether it is to be ordered, how much and how urgently. Where the rule has no
// answer the item keeps its own level and is ordered.
func (f reorderFacts) decide(ctx context.Context) (plugincaps.ReorderAdvice, logicinvoke.ResolveResult) {
	d := plugincaps.ReorderAdvice{Level: f.reorderPoint}
	r, ok := logicinvoke.ResolveOptional(ctx, inventoryReorderPolicyLogicKey, map[string]any{
		"product_id":          f.productID,
		"variant_id":          f.variantID,
		"sku":                 f.sku,
		"warehouse_id":        f.warehouseID,
		"on_hand":             f.onHand,
		"reorder_point":       f.reorderPoint,
		"reorder_quantity":    max(f.reorderQuantity, 0),
		"max_stock_level":     max(f.maxStockLevel, 0),
		"warehouse_max_stock": f.warehouseMax,
		"lead_time_days":      max(f.leadTimeDays, 0),
		"unit_cost":           max(f.unitCost, 0),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return d, r
	}
	if level, found := logicinvoke.FloatOutput(r.Output, "low_stock_level"); found && level > 0 {
		d.Level = level
	}
	if b, found := logicinvoke.BoolOutput(r.Output, "reorder"); found {
		d.HeldBack = !b
	}
	if qty, found := logicinvoke.FloatOutput(r.Output, "suggested_quantity"); found && qty > 0 {
		d.SuggestedQuantity = money.Round(qty, money.MaxDecimals)
	}
	d.Priority = strings.TrimSpace(crud.Stringify(r.Output["priority"]))
	if f.warehouseMax > 0 && r.Source.Own() {
		// A warehouse is filled up to its own maximum, never past it.
		room := max(money.Round(f.warehouseMax-f.onHand, money.MaxDecimals), 0)
		if d.SuggestedQuantity <= 0 || d.SuggestedQuantity > room {
			d.SuggestedQuantity = room
		}
		d.HeldBack = d.HeldBack || (room == 0 && f.onHand <= d.Level)
	}
	return d, r
}

// reorderPolicy asks the rule about item, now at onHand: over every warehouse
// (warehouseID is then the one the stock left), or in a warehouse with levels of
// its own. own is the item's level or that warehouse's levels. The decision is
// recorded on the collector of ctx (logicinvoke.WithDecisions) like any other
// rule's.
func reorderPolicy(ctx context.Context, product, variant map[string]any, item stockItem, warehouseID string, onHand float64, own warehouseLevel) plugincaps.ReorderAdvice {
	reorderQty := conv.ToFloat64(variant["reorder_quantity"])
	if reorderQty <= 0 {
		reorderQty = conv.ToFloat64(product["reorder_quantity"])
	}
	unitCost := productfields.UnitCost(variant)
	if unitCost <= 0 {
		unitCost = productfields.UnitCost(product)
	}
	sku := strings.TrimSpace(conv.AsString(variant["sku"]))
	if sku == "" {
		sku = strings.TrimSpace(conv.AsString(product["sku"]))
	}
	d, _ := reorderFacts{
		productID: item.productID, variantID: item.variantID, sku: sku, warehouseID: warehouseID,
		warehouseMax: own.maximum, onHand: onHand, reorderPoint: own.reorder,
		reorderQuantity: reorderQty, maxStockLevel: conv.ToFloat64(product["max_stock_level"]),
		leadTimeDays: conv.ToFloat64(product["lead_time_days"]), unitCost: unitCost,
	}.decide(ctx)
	// Without a rule (or one that suggests nothing), the item's own reorder
	// quantity is what to order: the low-stock workflow tells staff.
	if d.SuggestedQuantity <= 0 && reorderQty > 0 {
		d.SuggestedQuantity = money.Round(reorderQty, money.MaxDecimals)
	}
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
