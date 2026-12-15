package plugincaps

import (
	"strings"
	"testing"
)

func TestValidateTrackedSelection_SerialAndBatch(t *testing.T) {
	sel := TrackedSelection{Serials: []string{" A1", "A2 "}, Quantity: 2}
	if err := ValidateTrackedSelection(TrackingFlags{Serial: true, Name: "Widget"}, &sel, TrackingValidateOptions{Exclusive: true}); err != nil {
		t.Fatal(err)
	}
	if sel.Serials[0] != "A1" || sel.Serials[1] != "A2" {
		t.Fatalf("serials = %v", sel.Serials)
	}
	sel = TrackedSelection{Serials: []string{"A1"}, BatchNumber: "B", Quantity: 1}
	if err := ValidateTrackedSelection(TrackingFlags{Serial: true, Name: "Widget"}, &sel, TrackingValidateOptions{Exclusive: true}); err == nil || !strings.Contains(err.Error(), "not a batch") {
		t.Fatalf("err = %v", err)
	}
	sel = TrackedSelection{Quantity: 5}
	if err := ValidateTrackedSelection(TrackingFlags{Batch: true, Name: "Lot"}, &sel, TrackingValidateOptions{Exclusive: true}); err == nil || !strings.Contains(err.Error(), "batch number") {
		t.Fatalf("err = %v", err)
	}
	sel = TrackedSelection{Serials: []string{"X"}, Quantity: 1}
	if err := ValidateTrackedSelection(TrackingFlags{Serial: true, Name: "Widget"}, &sel, TrackingValidateOptions{}); err != nil {
		t.Fatal(err)
	}
}
