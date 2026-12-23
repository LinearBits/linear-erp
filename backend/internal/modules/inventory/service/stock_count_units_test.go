package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

func TestReadCountedUnits(t *testing.T) {
	serial, batch, plain := productTracking{serial: true, name: "Phone"}, productTracking{batch: true, name: "Milk"}, productTracking{name: "Rice"}
	number := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name     string
		tracking productTracking
		serials  []string
		batches  []types.CountedBatch
		quantity *float64
		want     *float64
		err      string
	}{
		{"nothing counted", serial, nil, nil, nil, nil, ""},
		{"counted as none", serial, nil, nil, number(0), number(0), ""},
		{"serials make the quantity", serial, []string{" S2 ", "S1"}, nil, nil, number(2), ""},
		{"a serial twice", serial, []string{"S1", "S1"}, nil, nil, nil, "listed twice"},
		{"fewer serials than counted", serial, []string{"S1"}, nil, number(2), nil, "come to 1, not 2"},
		{"a quantity without serials", serial, nil, nil, number(2), nil, "come to 0, not 2"},
		{"batches make the quantity", batch, nil, []types.CountedBatch{{BatchNumber: "B", Quantity: 1.5}, {BatchNumber: "A", Quantity: 2}, {BatchNumber: "B", Quantity: 1}}, nil, number(4.5), ""},
		{"a batch without its number", batch, nil, []types.CountedBatch{{Quantity: 1}}, nil, nil, "batch number"},
		{"two expiry dates", batch, nil, []types.CountedBatch{{BatchNumber: "A", ExpiryDate: "2030-01-01", Quantity: 1}, {BatchNumber: "A", ExpiryDate: "2030-01-02", Quantity: 1}}, nil, nil, "two expiry dates"},
		{"less than nothing", batch, nil, []types.CountedBatch{{BatchNumber: "A", Quantity: -1}}, nil, nil, "zero or more"},
		{"serials of an untracked item", plain, []string{"S1"}, nil, number(1), nil, "not kept by serial number"},
		{"batches of an untracked item", plain, nil, []types.CountedBatch{{BatchNumber: "A", Quantity: 1}}, number(1), nil, "not kept by batch"},
		{"an untracked item", plain, nil, nil, number(3), number(3), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, got, err := readCountedUnits(tc.tracking, tc.serials, tc.batches, tc.quantity)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("quantity = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

func TestUnitDifference(t *testing.T) {
	books := shelfUnits{serials: map[string]bool{"S1": true, "S2": true}, batches: map[string]types.CountedBatch{
		"A": {BatchNumber: "A", ExpiryDate: "2030-01-31", Quantity: 10}, "B": {BatchNumber: "B", Quantity: 5}, "C": {BatchNumber: "C"},
	}}
	got := unitDifference([]string{"S2", "S3"}, []types.CountedBatch{{BatchNumber: "A", ExpiryDate: "2031-01-01", Quantity: 12}, {BatchNumber: "D", ExpiryDate: "2030-05-01", Quantity: 1}}, books)
	want := countDifference{
		SerialsMissing: []string{"S1"}, SerialsFound: []string{"S3"},
		Batches: []types.CountedBatch{{BatchNumber: "A", ExpiryDate: "2030-01-31", Quantity: 2}, {BatchNumber: "B", Quantity: -5}, {BatchNumber: "D", ExpiryDate: "2030-05-01", Quantity: 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("difference = %+v, want %+v", got, want)
	}
	if !unitDifference([]string{"S1", "S2"}, []types.CountedBatch{{BatchNumber: "A", Quantity: 10}, {BatchNumber: "B", Quantity: 5}}, books).empty() {
		t.Fatal("what the books have is no difference")
	}
}
