package plugincaps

import (
	"math"
	"testing"
)

func TestReceiptStockRejectsInvalidQuantitiesCostsAndWarehouse(t *testing.T) {
	opts := ReceiptStockOptions{ReferenceID: "r1", MovementType: "goods_receipt"}
	for _, quantity := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -1} {
		if _, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: "p1", WarehouseID: "wh1", Quantity: quantity}}, opts); err == nil {
			t.Errorf("invalid quantity %v accepted", quantity)
		}
	}
	for _, cost := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1} {
		if _, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: "p1", WarehouseID: "wh1", Quantity: 1, UnitCost: cost}}, opts); err == nil {
			t.Errorf("invalid cost %v accepted", cost)
		}
	}
	if _, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: "p1", Quantity: 1}}, opts); err == nil {
		t.Fatal("receipt without warehouse accepted")
	}
	if _, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: "p1", WarehouseID: "wh1", Quantity: 2, UnitCost: math.MaxFloat64}}, opts); err == nil {
		t.Fatal("overflowing receipt line value accepted")
	}
	items, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: " p1 ", VariantID: " v1 ", WarehouseID: "  ", Quantity: 1}}, ReceiptStockOptions{ReferenceID: " r1 ", MovementType: " goods_receipt ", DefaultWarehouseID: " wh1 "})
	if err != nil || items[0].ProductID != "p1" || items[0].WarehouseID != "wh1" || items[0].ReferenceID != "r1" {
		t.Fatalf("identifiers not normalized: %v, %v", items, err)
	}
}

func TestTrackingRejectsNonFiniteQuantity(t *testing.T) {
	for _, quantity := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, flags := range []TrackingFlags{{}, {Serial: true}, {Batch: true}} {
			if err := ValidateTrackedSelection(flags, &TrackedSelection{Quantity: quantity, BatchNumber: "b1"}, TrackingValidateOptions{}); err == nil {
				t.Errorf("tracking flags %v accepted quantity %v", flags, quantity)
			}
		}
	}
}
