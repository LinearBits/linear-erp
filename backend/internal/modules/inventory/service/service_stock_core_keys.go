package service

import (
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// key is the stock row the command moves: the variant's for a variant line.
func (cmd stockMutationCommand) key() types.StockKey {
	return types.StockKey{ProductID: cmd.ProductID, VariantID: cmd.VariantID, WarehouseID: cmd.WarehouseID}
}

// stockItem is a product, or one variant of it: what a cost and a low-stock
// level belong to.
type stockItem struct{ productID, variantID string }

func (cmd stockMutationCommand) item() stockItem {
	return stockItem{productID: cmd.ProductID, variantID: cmd.VariantID}
}

type stockMovementKey struct {
	productID     string
	warehouseID   string
	referenceType string
	referenceID   string
	variantID     string
}

func stockMovementDedupKey(cmd stockMutationCommand) stockMovementKey {
	return stockMovementKey{
		productID:     cmd.ProductID,
		warehouseID:   cmd.WarehouseID,
		referenceType: cmd.ReferenceType,
		referenceID:   cmd.ReferenceID,
		variantID:     cmd.VariantID,
	}
}

// idempotentStockSkipItem reports a replayed line at the row's current stock
// and the cost its recorded movement moved at.
func idempotentStockSkipItem(cmd stockMutationCommand, level *types.StockLevel, unitCost float64) map[string]any {
	item := stockUpdatedItem(cmd, level)
	item["quantity_change"] = 0
	item["idempotent_skip"] = true
	item["unit_cost"] = unitCost
	return item
}

func atomicStockUpdatedItem(cmd stockMutationCommand, level *types.StockLevel, unitCost float64) map[string]any {
	item := stockUpdatedItem(cmd, level)
	item["quantity_change"] = cmd.Delta
	item["unit_cost"] = unitCost
	return item
}

func stockUpdatedItem(cmd stockMutationCommand, level *types.StockLevel) map[string]any {
	item := map[string]any{
		"product_id":    cmd.ProductID,
		"warehouse_id":  cmd.WarehouseID,
		"new_quantity":  0.0,
		"new_available": 0.0,
	}
	if cmd.VariantID != "" {
		item["variant_id"] = cmd.VariantID
	}
	if level != nil {
		item["new_quantity"] = level.QuantityOnHand
		item["new_available"] = level.QuantityAvailable
	}
	return item
}

func atomicStockResponseItems(updated []map[string]any) []types.AtomicStockUpdateItemResponse {
	resItems := make([]types.AtomicStockUpdateItemResponse, 0, len(updated))
	for _, item := range updated {
		resItems = append(resItems, types.AtomicStockUpdateItemResponse{
			ProductID:      crud.Stringify(item["product_id"]),
			VariantID:      crud.Stringify(item["variant_id"]),
			WarehouseID:    crud.Stringify(item["warehouse_id"]),
			QuantityChange: conv.ToFloat64(item["quantity_change"]),
			NewQuantity:    conv.ToFloat64(item["new_quantity"]),
			NewAvailable:   conv.ToFloat64(item["new_available"]),
			UnitCost:       conv.ToFloat64(item["unit_cost"]),
		})
	}
	return resItems
}
