package orderbilling

import (
	"reflect"
	"testing"
)

func part(delivery string, line, orderLine int, quantity float64) DeliveredPart {
	return DeliveredPart{DeliveryID: delivery, Line: line, OrderLine: orderLine, Quantity: quantity}
}

func TestToShipCountsWhatLeftStockOnce(t *testing.T) {
	for name, c := range map[string]struct {
		item                      map[string]any
		toShip, unbilled, shipped float64
	}{
		"nothing yet":                           {map[string]any{"quantity": 6.0}, 6, 0, 0},
		"delivered only":                        {map[string]any{"quantity": 6.0, DeliveredField: 4.0}, 2, 4, 0},
		"invoiced only":                         {map[string]any{"quantity": 6.0, InvoicedField: 2.0}, 4, 0, 2},
		"delivered, then invoiced":              {map[string]any{"quantity": 6.0, DeliveredField: 4.0, InvoicedField: 4.0, DeliveredInvoicedField: 4.0}, 2, 0, 0},
		"invoiced 5, 4 of them delivered":       {map[string]any{"quantity": 6.0, DeliveredField: 4.0, InvoicedField: 5.0, DeliveredInvoicedField: 4.0}, 1, 0, 1},
		"invoiced 2 first, then 4 delivered":    {map[string]any{"quantity": 6.0, DeliveredField: 4.0, InvoicedField: 2.0, DeliveredInvoicedField: 0.0}, 0, 4, 2},
		"more than ordered never goes negative": {map[string]any{"quantity": 1.0, DeliveredField: 2.0}, 0, 2, 0},
	} {
		if got := ToShip(c.item); got != c.toShip {
			t.Errorf("%s: %v to ship, want %v", name, got, c.toShip)
		}
		if got := DeliveredNotInvoiced(c.item); got != c.unbilled {
			t.Errorf("%s: %v delivered and not invoiced, want %v", name, got, c.unbilled)
		}
		if got := ShippedByInvoices(c.item); got != c.shipped {
			t.Errorf("%s: %v shipped by invoices, want %v", name, got, c.shipped)
		}
	}
}

func TestBillDeliveredTakesTheOldestFirst(t *testing.T) {
	sent := []DeliveredPart{part("d1", 0, 0, 2), part("d1", 1, 1, 5), part("d2", 0, 0, 3)}
	parts, left := BillDelivered(sent, 0, 4)
	if want := []DeliveredPart{part("d1", 0, 0, 2), part("d2", 0, 0, 2)}; !reflect.DeepEqual(parts, want) {
		t.Fatalf("billed %+v, want %+v", parts, want)
	}
	if want := []DeliveredPart{part("d1", 1, 1, 5), part("d2", 0, 0, 1)}; !reflect.DeepEqual(left, want) {
		t.Fatalf("left %+v, want %+v", left, want)
	}
	// What an issued invoice bills is not billed again.
	if got := Unbilled(sent, parts); !reflect.DeepEqual(got, left) {
		t.Fatalf("unbilled %+v, want %+v", got, left)
	}
	if parts, _ := BillDelivered(sent, 2, 4); len(parts) != 0 {
		t.Fatalf("a line nothing was delivered for bills %+v", parts)
	}
}

func TestBillDeliveredNamesItsUnits(t *testing.T) {
	sent := []DeliveredPart{{
		DeliveryID: "d1", Quantity: 5, SerialNumbers: []string{"A", "B", "C", "D", "E"},
		Batches: []Batch{{BatchNumber: "M1", Quantity: 3}, {BatchNumber: "M2", Quantity: 2}},
	}}
	parts, left := BillDelivered(sent, 0, 4)
	if len(parts) != 1 || !reflect.DeepEqual(parts[0].SerialNumbers, []string{"A", "B", "C", "D"}) ||
		!reflect.DeepEqual(parts[0].Batches, []Batch{{BatchNumber: "M1", Quantity: 3}, {BatchNumber: "M2", Quantity: 1}}) {
		t.Fatalf("billed %+v", parts)
	}
	if len(left) != 1 || !reflect.DeepEqual(left[0].SerialNumbers, []string{"E"}) || !reflect.DeepEqual(left[0].Batches, []Batch{{BatchNumber: "M2", Quantity: 1}}) {
		t.Fatalf("left %+v", left)
	}
}

func TestLineDeliveriesReadsStoredAndStampedLines(t *testing.T) {
	stored := map[string]any{DeliveriesField: []any{map[string]any{"delivery_id": "d1", "line": 2.0, "quantity": 1.5, "serial_numbers": []any{"A"}}}}
	want := []DeliveredPart{{DeliveryID: "d1", Line: 2, Quantity: 1.5, SerialNumbers: []string{"A"}}}
	for name, item := range map[string]map[string]any{"stored": stored, "stamped": {DeliveriesField: want}} {
		if got, err := LineDeliveries(item); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if _, err := LineDeliveries(map[string]any{DeliveriesField: []any{"d1"}}); err == nil {
		t.Error("an unreadable delivery list was accepted")
	}
	if got := JoinBatches([]Batch{{"M1", 1}}, []Batch{{"M1", 2}, {"M2", 1}}); !reflect.DeepEqual(got, []Batch{{"M1", 3}, {"M2", 1}}) {
		t.Errorf("joined %+v", got)
	}
}
