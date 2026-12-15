package productfields

import "github.com/LinearBits/linear-erp/internal/pkg/conv"

// ReorderPoint returns the effective low-stock threshold from a product row:
// reorder_level, or min_stock_level when no reorder level is set.
func ReorderPoint(row map[string]any) float64 {
	if row == nil {
		return 0
	}
	for _, key := range []string{"reorder_level", "min_stock_level"} {
		if v := conv.ToFloat64(row[key]); v > 0 {
			return v
		}
	}
	return 0
}

// UnitCost returns the product's cost_price.
func UnitCost(row map[string]any) float64 {
	if row == nil {
		return 0
	}
	return conv.ToFloat64(row["cost_price"])
}

// StockQuantity returns on-hand quantity from a stock level row map.
func StockQuantity(row map[string]any) float64 {
	if row == nil {
		return 0
	}
	return conv.ToFloat64(row["quantity_on_hand"])
}
