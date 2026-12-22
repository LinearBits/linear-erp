package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestCheckedBatches(t *testing.T) {
	b := func(number string, qty float64, expiry string) plugincaps.StockBatch {
		return plugincaps.StockBatch{BatchNumber: number, Quantity: qty, ExpiryDate: expiry}
	}
	got, err := checkedBatches([]plugincaps.StockBatch{b(" A ", 0.1, ""), b("B", 1, ""), b("A", 0.2, "2030-01-01")}, -1.3)
	if want := []plugincaps.StockBatch{b("A", 0.3, "2030-01-01"), b("B", 1, "")}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("merged = %+v (%v), want %+v", got, err, want)
	}
	for want, batches := range map[string][]plugincaps.StockBatch{
		"needs its batch number": {b(" ", 2, "")},
		"above zero":             {b("A", 0, "")},
		"four decimal places":    {b("A", 1.00001, "")},
		"YYYY-MM-DD":             {b("A", 2, "31/01/2030")},
		"two expiry dates":       {b("A", 1, "2030-01-01"), b("A", 1, "2030-01-02")},
		"must add up to 2":       {b("A", 1, "")},
	} {
		if _, err := checkedBatches(batches, 2); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("checkedBatches(%+v) = %v, want %q", batches, err, want)
		}
	}
}

func TestBatchPlacesTakeRecordedUnitsFirst(t *testing.T) {
	places := &batchPlaces{changed: map[batchPlace]bool{}, over: map[string]map[string]float64{"p": {}}, units: map[batchPlace]float64{
		{"b", "v", "w1"}: 1, {"b", "", "w1"}: 2, {"b", "v", ""}: 3, {"b", "", ""}: 4, {"b", "v", "w2"}: 50, {"b", "x", "w1"}: 50,
	}}
	at := batchPlace{"b", "v", "w1"}
	if have, err := places.move(t.Context(), at, "p", -7); err != nil || have != 7 {
		t.Fatalf("taking 7 = %v (%v)", have, err)
	}
	if places.units[at] != 0 || places.units[batchPlace{"b", "", "w1"}] != 0 || places.units[batchPlace{"b", "v", ""}] != 0 ||
		places.units[batchPlace{"b", "", ""}] != 3 || len(places.changed) != 4 {
		t.Fatalf("places = %v (changed %v)", places.units, places.changed)
	}
	if have, err := places.move(t.Context(), at, "p", -4); err != nil || have != 3 || places.units[batchPlace{"b", "", ""}] != 3 {
		t.Fatalf("taking more than is in reach = %v (%v), places %v", have, err, places.units)
	}
}
