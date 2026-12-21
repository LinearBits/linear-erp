package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// transferLegMovements move stock between the company's own warehouses (out
// into transit, in from it, back on a cancel): none of them is low stock.
var transferLegMovements = map[string]bool{
	"transfer_out":      true,
	"transfer_in":       true,
	"transfer_rollback": true,
}

// publishStockLowCrossings emits stock.low once per item (a variant, or a
// product without variants) whose stock a batch took down across its reorder
// level. Like the low stock list, the item's stock is its on-hand over every
// warehouse: a transfer between warehouses, or a sale from a small branch of
// a well-stocked item, is not low stock, and a sale that takes the total
// below the level is, whichever warehouse it left. changed are the batch's
// applied lines (atomicStockUpdatedItem); rows are their items' rows, nil to
// read them here.
func (s *DefaultService) publishStockLowCrossings(ctx context.Context, tenantID, companyID string, changed []map[string]any, rows stockItemRows) error {
	net := map[stockItem]float64{}
	warehouse := map[stockItem]string{}
	var order []stockItem
	for _, it := range changed {
		key := stockItem{crud.Stringify(it["product_id"]), crud.Stringify(it["variant_id"])}
		if key.productID == "" {
			continue
		}
		if _, seen := net[key]; !seen {
			order = append(order, key)
		}
		delta := conv.ToFloat64(it["quantity_change"])
		net[key] += delta
		// The warehouse the stock left is the one the event names.
		if delta < 0 && warehouse[key] == "" {
			warehouse[key] = crud.Stringify(it["warehouse_id"])
		}
	}
	order = slices.DeleteFunc(order, func(key stockItem) bool {
		return money.Round(net[key], money.MaxDecimals) >= 0
	})
	if len(order) == 0 {
		return nil
	}
	totals := make([]plugincaps.EntityRead, len(order))
	for i, key := range order {
		var err error
		if totals[i], err = stockQuantityRead(ctx, key.productID, key.variantID, "quantity_on_hand"); err != nil {
			return err
		}
	}
	found, err := plugincaps.ReadEach(ctx, s.Repo(), totals)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "inventory.stock_quantity.sum_levels_failed", "inventory.service", "sum_levels", err,
		)
	}
	if rows == nil {
		if rows, err = s.stockItemRows(ctx, order); err != nil {
			return err
		}
	}
	companyLevel := sync.OnceValue(func() float64 {
		return s.companyLowStockLevel(s.ContextWithOp(ctx, "publishStockLowCrossings"), tenantID, companyID)
	})
	for i, key := range order {
		if err := s.publishStockLowIfNeeded(ctx, tenantID, companyID, key, warehouse[key], rows, companyLevel,
			money.Round(found[i].Sum, money.MaxDecimals), money.Round(net[key], money.MaxDecimals)); err != nil {
			return err
		}
	}
	return nil
}

// publishStockLowIfNeeded emits stock.low when a move takes an item's stock
// (newQty, over every warehouse) from above its low-stock level to at or
// below it. The level is the one the low stock list uses: the variant's own
// reorder or minimum level, else the product's, else the company's low-stock
// level for items without their own; the company's inventory.reorder.policy
// rule may replace it, veto the event and add the suggested quantity and
// priority a reorder workflow uses. An item without a positive level is
// never low. Moves that keep an item low do not repeat the event, so a
// workflow (a reorder, a notification) runs once per crossing.
func (s *DefaultService) publishStockLowIfNeeded(
	ctx context.Context,
	tenantID, companyID string,
	item stockItem,
	warehouseID string,
	rows stockItemRows,
	companyLevel func() float64,
	newQty, delta float64,
) error {
	productID, variantID := item.productID, item.variantID
	product, variant := rows.product(productID), rows.variant(variantID)
	minLevel := productfields.ReorderPoint(variant)
	if minLevel <= 0 {
		if product == nil {
			return nil
		}
		minLevel = productfields.ReorderPoint(product)
	}
	if minLevel <= 0 {
		minLevel = companyLevel()
	}
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	policy := reorderPolicy(ctx, product, variant, productID, variantID, warehouseID, newQty, minLevel)
	level := policy.level
	if !policy.reorder || level <= 0 || newQty > level || newQty-delta <= level {
		return nil
	}
	name, sku := productLabel(product, variant)
	payload := map[string]any{
		"product_id":   productID,
		"product_name": name,
		// {{entity.name}} in a workflow: the product that ran low.
		"name":         name,
		"sku":          sku,
		"warehouse_id": warehouseID,
		"quantity":     newQty,
		"min_level":    level,
		"entity_type":  "stock_level",
	}
	if variantID != "" {
		payload["variant_id"] = variantID
	}
	if policy.suggestedQuantity > 0 {
		payload["suggested_quantity"] = policy.suggestedQuantity
	}
	if policy.priority != "" {
		payload["priority"] = policy.priority
	}
	if err := s.PublishEventTx(ctx, events.StockLow, tenantID, companyID, productID, payload); err != nil {
		return s.LogInfraError(ctx, "publish_stock_low", err)
	}
	return s.storeStockLevelDecisions(ctx, tenantID, companyID, productID, variantID, warehouseID, decisions)
}

// companyLowStockLevel is the company's low-stock level for items without
// their own (0: off, also when the setting cannot be read).
func (s *DefaultService) companyLowStockLevel(ctx context.Context, tenantID, companyID string) float64 {
	settings, err := inventorysettings.ReadInventory(ctx, s.deps.CRUD, tenantID, companyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.low_stock_level.read_settings_failed",
			logging.ErrorAttr(err),
			slog.String("company_id", companyID),
		)
		return 0
	}
	return settings.DefaultReorderLevel
}

// productLabel is how an event names the stock item it is about, so a
// workflow can say which product: the variant's own name and SKU where it has
// them, else the product's.
func productLabel(product, variant map[string]any) (name, sku string) {
	name, sku = conv.AsString(product["name"]), conv.AsString(product["sku"])
	if v := strings.TrimSpace(conv.AsString(variant["name"])); v != "" {
		name = v
	}
	if v := strings.TrimSpace(conv.AsString(variant["sku"])); v != "" {
		sku = v
	}
	return name, sku
}
