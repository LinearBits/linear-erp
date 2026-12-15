package productfields

import "testing"

func TestReorderPoint(t *testing.T) {
	tests := []struct {
		name string
		row  map[string]any
		want float64
	}{
		{"reorder_level", map[string]any{"reorder_level": 12.0}, 12},
		{"min_stock_level fallback", map[string]any{"min_stock_level": 5.0}, 5},
		{"reorder_level wins over min", map[string]any{"reorder_level": 10.0, "min_stock_level": 3.0}, 10},
		{"zero reorder_level falls through", map[string]any{"reorder_level": 0.0, "min_stock_level": 4.0}, 4},
		{"empty", map[string]any{}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReorderPoint(tc.row); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestStockQuantity(t *testing.T) {
	if got := StockQuantity(map[string]any{"quantity_on_hand": 7.0}); got != 7 {
		t.Fatalf("got %v", got)
	}
}

func TestUnitCost(t *testing.T) {
	if got := UnitCost(map[string]any{"cost_price": 2.0}); got != 2 {
		t.Fatalf("got %v", got)
	}
}
