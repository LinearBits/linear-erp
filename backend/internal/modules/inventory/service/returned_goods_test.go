package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestTakeReturnedLots(t *testing.T) {
	lamp, phone, milk := bundleKey("lamp", ""), bundleKey("phone", ""), bundleKey("milk", "")
	lots := func() []*returnedLot {
		return []*returnedLot{
			{key: lamp, warehouse: "north", left: 2}, {key: lamp, warehouse: "south", left: 3},
			{key: phone, warehouse: "north", serials: []string{"A", "B"}, left: 2}, {key: phone, warehouse: "south", serials: []string{"C"}, left: 1},
			{key: milk, warehouse: "north", batch: "M1", left: 2}, {key: milk, warehouse: "north", batch: "M2", left: 4},
		}
	}
	all := lots()
	taken, err := takeReturnedLots(all, plugincaps.ReturnedGoodsLine{ProductID: "lamp", Quantity: 3})
	if err != nil || len(taken) != 2 || taken[0].warehouse != "north" || taken[0].quantity != 2 || taken[1].quantity != 1 {
		t.Fatalf("lamps = %+v, %v", taken, err)
	}
	if taken, err = takeReturnedLots(all, plugincaps.ReturnedGoodsLine{ProductID: "lamp", Quantity: 2}); err != nil || len(taken) != 1 || taken[0].warehouse != "south" {
		t.Fatalf("the rest of the lamps = %+v, %v", taken, err)
	}
	if _, err = takeReturnedLots(all, plugincaps.ReturnedGoodsLine{ProductID: "lamp", Quantity: 1}); err == nil {
		t.Fatal("a sixth lamp was taken out of five")
	}
	taken, err = takeReturnedLots(lots(), plugincaps.ReturnedGoodsLine{ProductID: "phone", Quantity: 2, SerialNumbers: []string{"B", "C"}})
	if err != nil || len(taken) != 2 || !slices.Equal(taken[0].serials, []string{"B"}) || !slices.Equal(taken[1].serials, []string{"C"}) {
		t.Fatalf("phones = %+v, %v", taken, err)
	}
	taken, err = takeReturnedLots(lots(), plugincaps.ReturnedGoodsLine{ProductID: "milk", Quantity: 3, Batches: []plugincaps.StockBatch{{BatchNumber: "M2", Quantity: 3}}})
	if err != nil || len(taken) != 1 || taken[0].batch != "M2" || taken[0].quantity != 3 {
		t.Fatalf("milk = %+v, %v", taken, err)
	}
	for want, line := range map[string]plugincaps.ReturnedGoodsLine{
		"choose the serial numbers": {ProductID: "phone", Quantity: 1},
		"did not come back":         {ProductID: "phone", Quantity: 1, SerialNumbers: []string{"Z"}},
		"one serial number for":     {ProductID: "phone", Quantity: 2, SerialNumbers: []string{"A"}},
		"of batch M1 came back":     {ProductID: "milk", Quantity: 3, Batches: []plugincaps.StockBatch{{BatchNumber: "M1", Quantity: 3}}},
	} {
		if _, err := takeReturnedLots(lots(), line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", line, err, want)
		}
	}
}
