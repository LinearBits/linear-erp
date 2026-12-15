package inventory

import (
	"context"
	"errors"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// fakeStockFacts is catalog.stock_facts over a fixed set of tracking flags.
type fakeStockFacts struct {
	plugincaps.CatalogStockFactsPort
	flags map[plugincaps.TrackingKey]plugincaps.TrackingFlags
	err   error
	asked []plugincaps.TrackingKey
}

func (f *fakeStockFacts) ProductTracking(_ context.Context, _, _ string, keys []plugincaps.TrackingKey) (map[plugincaps.TrackingKey]plugincaps.TrackingFlags, error) {
	f.asked = keys
	return f.flags, f.err
}

func TestInventoryTrackingReadsCatalogFlags(t *testing.T) {
	serial := plugincaps.TrackingKey{ProductID: "p-serial"}
	batch := plugincaps.TrackingKey{ProductID: "p-style", VariantID: "v-1"}
	facts := &fakeStockFacts{flags: map[plugincaps.TrackingKey]plugincaps.TrackingFlags{
		serial: {Serial: true},
		batch:  {Batch: true},
	}}
	port := NewInventoryTrackingPort(nil, func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
		return facts, true, nil
	})
	ctx := context.Background()

	got, err := port.ProductTracking(ctx, "t", "c", []plugincaps.TrackingKey{serial, batch})
	if err != nil {
		t.Fatal(err)
	}
	if !got[serial].Serial || got[serial].Batch || !got[batch].Batch || got[batch].Serial {
		t.Fatalf("flags = %+v", got)
	}

	missing := plugincaps.TrackingKey{ProductID: "p-gone"}
	if _, err := port.ProductTracking(ctx, "t", "c", []plugincaps.TrackingKey{serial, missing}); !apperr.IsBadRequest(err) {
		t.Fatalf("a product catalog does not have: err %v, want a validation error", err)
	}

	facts.err = errors.New("catalog down")
	if _, err := port.ProductTracking(ctx, "t", "c", []plugincaps.TrackingKey{serial}); !errors.Is(err, facts.err) {
		t.Fatalf("catalog failure: err %v", err)
	}
}

// Without catalog (not built, or disabled for the tenant) nothing is tracked:
// a goods receipt records no serials or batches instead of failing.
func TestInventoryTrackingWithoutCatalogTracksNothing(t *testing.T) {
	keys := []plugincaps.TrackingKey{{ProductID: "p-1"}, {ProductID: "p-2", VariantID: "v-2"}}
	for name, source := range map[string]func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error){
		"unavailable": func(context.Context) (plugincaps.CatalogStockFactsPort, bool, error) { return nil, false, nil },
		"unset":       nil,
	} {
		got, err := NewInventoryTrackingPort(nil, source).ProductTracking(context.Background(), "t", "c", keys)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != len(keys) || got[keys[0]].Serial || got[keys[1]].Batch {
			t.Fatalf("%s: flags = %+v, want every key untracked", name, got)
		}
	}
}

// A goods receipt registers its serials here. A movement lists them joined by
// ", ", so a serial holding a comma is refused before any of them is written.
func TestRecordTrackingRefusesASerialWithAComma(t *testing.T) {
	port := NewInventoryTrackingPort(nil, nil)
	err := port.RecordTracking(context.Background(), "t", "c", "u", plugincaps.InventoryTrackingHead{ID: "gr-1", Number: "GR-1"},
		[]plugincaps.InventoryTrackingLine{
			{ProductID: "p-1", WarehouseID: "w-1", Quantity: 1, SerialNumbers: []string{"SN-1"}},
			{ProductID: "p-1", WarehouseID: "w-1", Quantity: 1, SerialNumbers: []string{"A,B"}},
		})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "serial number A,B contains a comma") {
		t.Fatalf("err = %v, want a validation error naming the comma", err)
	}
}
