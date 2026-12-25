package service

import (
	"math"
	"testing"
)

func TestInvoiceStockLinesRejectMalformedItemsAndQuantity(t *testing.T) {
	for _, raw := range []any{"not json", `{"product_id":"p1"}`, `null`, `[null]`} {
		if _, err := invoiceItemLines(map[string]any{"items": raw}); err == nil {
			t.Errorf("accepted malformed invoice items %v", raw)
		}
	}
	for _, qty := range []any{"unknown", 0, math.Inf(1)} {
		if _, err := invoiceItemLines(map[string]any{"items": []map[string]any{{"product_id": "p1", "quantity": qty}}}); err == nil {
			t.Errorf("accepted invalid product quantity %v", qty)
		}
	}
	lines, err := invoiceItemLines(map[string]any{
		"warehouse_id": "w1",
		"items": []map[string]any{
			{"description": "delivery", "quantity": 1},
			{"product_id": "p1", "quantity": 2},
			{"product_id": "p1", "quantity": "3"},
			// A booking's cancellation or no-show fee hands nothing over.
			{"product_id": "p1", "quantity": 1, "no_stock": true, "appointment_id": "ap-1"},
			{"product_id": "p2", "quantity": 1, "no_stock": true, "serial_numbers": []string{"S1"}},
		},
	})
	if err != nil || len(lines) != 1 || lines[0].Quantity != 5 || lines[0].WarehouseID != "w1" {
		t.Fatalf("valid invoice lines = %+v, err = %v", lines, err)
	}
}

func TestCreditNoteRestockLinesRejectMalformedItems(t *testing.T) {
	if _, err := creditNoteRestockLines(map[string]any{"items": "broken"}); err == nil {
		t.Fatal("malformed credit note items skipped")
	}
	lines, err := creditNoteRestockLines(map[string]any{"items": []map[string]any{
		{"product_id": "p1", "quantity": 2, "restock": true},
		{"product_id": "p2", "quantity": 1, "restock": false},
	}})
	if err != nil || len(lines) != 1 || lines[0].ProductID != "p1" {
		t.Fatalf("credit note restock lines = %+v, err = %v", lines, err)
	}
}

// A restock re-enters at the cost the goods left at (a zero cost too, so the
// void blends nothing the journal does not reverse); goods going out again on
// a credit note's void leave at the current average, costed under the lock.
func TestRestockItemFromMovement_CarriesOriginalUnitCost(t *testing.T) {
	issued := map[string]any{
		"product_id":         "p1",
		"product_variant_id": "v1",
		"warehouse_id":       "w1",
		"quantity":           -2.0,
		"unit_cost":          7.5,
	}
	in := restockItemFromMovement(issued, true)
	if in.ProductID != "p1" || in.VariantID != "v1" || in.WarehouseID != "w1" {
		t.Fatalf("identity: %+v", in)
	}
	if in.QuantityChange != 2 || in.UnitCost != 7.5 || !in.UnitCostProvided {
		t.Fatalf("inbound qty=%v cost=%v provided=%v, want 2 @ 7.5 provided", in.QuantityChange, in.UnitCost, in.UnitCostProvided)
	}

	out := restockItemFromMovement(issued, false)
	if out.QuantityChange != -2 || out.UnitCost != 0 || out.UnitCostProvided {
		t.Fatalf("outbound qty=%v cost=%v, want -2 at the current average", out.QuantityChange, out.UnitCost)
	}

	free := restockItemFromMovement(map[string]any{"product_id": "p1", "quantity": -1.0, "unit_cost": 0.0}, true)
	if free.UnitCost != 0 || !free.UnitCostProvided {
		t.Fatalf("a zero-cost issue must come back at zero cost: %+v", free)
	}

	cogs := math.Abs(in.QuantityChange) * in.UnitCost
	if cogs != 15 {
		t.Fatalf("COGS parity total=%v, want 15", cogs)
	}
}
