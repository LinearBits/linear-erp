package service

import (
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestSplitOverLots(t *testing.T) {
	const shop, depot = "shop", "depot"
	lots := func() []*stockLot {
		return []*stockLot{
			{key: "crate|", warehouse: depot, left: 4},
			{key: "crate|", warehouse: shop, left: 2},
			{key: "phone|", warehouse: depot, serials: []string{"P1", "P2"}, left: 2},
			{key: "milk|", warehouse: shop, batch: "M1", left: 1},
			{key: "milk|", warehouse: depot, batch: "M1", left: 2},
			{key: "milk|", warehouse: depot, batch: "M2", left: 5},
		}
	}
	item := func(product, warehouse string, quantity float64) types.StockUpdateItem {
		return types.StockUpdateItem{ProductID: product, WarehouseID: warehouse, QuantityChange: quantity}
	}
	with := func(it types.StockUpdateItem, serials []string, batches ...plugincaps.StockBatch) types.StockUpdateItem {
		it.SerialNumbers, it.Batches = serials, batches
		return it
	}
	m := func(number string, quantity float64) plugincaps.StockBatch {
		return plugincaps.StockBatch{BatchNumber: number, Quantity: quantity}
	}
	for name, tc := range map[string]struct{ back, want []types.StockUpdateItem }{
		"the line's own warehouse first": {
			[]types.StockUpdateItem{item("crate", shop, 3)},
			[]types.StockUpdateItem{item("crate", shop, 2), item("crate", depot, 1)},
		},
		"past what is on record goes to the line's own": {
			[]types.StockUpdateItem{item("crate", shop, 7.5)},
			[]types.StockUpdateItem{item("crate", shop, 3.5), item("crate", depot, 4)},
		},
		"two lines never take the same units": {
			[]types.StockUpdateItem{item("crate", depot, 3), item("crate", shop, 3)},
			[]types.StockUpdateItem{item("crate", depot, 4), item("crate", shop, 2)},
		},
		"a serial number where it was, an unknown one to the line's own": {
			[]types.StockUpdateItem{with(item("phone", shop, 2), []string{"P2", "P9"})},
			[]types.StockUpdateItem{with(item("phone", depot, 1), []string{"P2"}), with(item("phone", shop, 1), []string{"P9"})},
		},
		"each batch where it was": {
			[]types.StockUpdateItem{with(item("milk", shop, 4), nil, m("M2", 2), m("M1", 2))},
			[]types.StockUpdateItem{with(item("milk", depot, 3), nil, m("M2", 2), m("M1", 1)), with(item("milk", shop, 1), nil, m("M1", 1))},
		},
		"a product with nothing on record": {
			[]types.StockUpdateItem{item("lid", shop, 2)},
			[]types.StockUpdateItem{item("lid", shop, 2)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			left := lots()
			var got []types.StockUpdateItem
			for _, it := range tc.back {
				got = splitOverLots(got, it, left)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}
