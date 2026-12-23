package orderbilling

import (
	"testing"
)

func order() []Line {
	lines, _ := ParseLines([]any{
		map[string]any{"product_id": "p1", "quantity": 4.0, "unit_price": 50.0, "discount": 20.0},
		map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 40.0},
		map[string]any{"description": "Setup", "quantity": 1.0, "unit_price": 20.0, "discount": 10.0, "discount_type": "percent"},
	})
	return lines
}

func TestAllocateBillsOpenQuantitiesAtTheOrdersTerms(t *testing.T) {
	o := order()
	inv, _ := ParseLines([]any{
		map[string]any{"product_id": "p1", "quantity": 3.0, "unit_price": 50.0, "discount": 15.0},
		map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 40.0},
		map[string]any{"description": "setup", "quantity": 1.0, "unit_price": 20.0, "discount": 10.0, "discount_type": "percent"},
	})
	assigned, open, err := Allocate(o, []float64{4, 2, 1}, inv)
	if err != nil {
		t.Fatal(err)
	}
	if assigned[0] != 0 || assigned[1] != 1 || assigned[2] != 2 {
		t.Fatalf("assigned = %v", assigned)
	}
	if open[0] != 1 || open[1] != 0 || open[2] != 0 || Closes(open) {
		t.Fatalf("open = %v, want 1 left on the first line", open)
	}
	if _, _, err := Allocate(o, open, inv[:1]); err == nil {
		t.Fatal("billed 3 where 1 is open")
	}
	named, _ := ParseLines([]any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 40.0, LineField: 0}})
	if _, _, err := Allocate(o, []float64{4, 2, 1}, named); err == nil {
		t.Fatal("a line billed the order line it names at another price")
	}
}

func TestRemainingCountsIssuedInvoices(t *testing.T) {
	o := order()
	first, _ := ParseLines([]any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 40.0, LineField: 1}})
	legacy, _ := ParseLines([]any{map[string]any{"product_id": "p1", "quantity": 4.0, "unit_price": 50.0, "discount": 20.0}})
	open := Remaining(o, [][]Line{first, legacy})
	if open[0] != 0 || open[1] != 1 || open[2] != 1 {
		t.Fatalf("open = %v, want [0 1 1]", open)
	}
}

func TestDiscountsAreShared(t *testing.T) {
	o := order()
	if got := o[0].DiscountFor(1); got != 5 {
		t.Fatalf("fixed discount for 1 of 4 = %v, want 5", got)
	}
	if got := o[2].DiscountFor(1); got != 10 {
		t.Fatalf("percent discount = %v, want the same 10%%", got)
	}
	if got := HeaderDiscount(10, 198, 45, 0, false, 2); got != 2.27 {
		t.Fatalf("share of the order discount = %v, want 2.27", got)
	}
	if got := HeaderDiscount(10, 198, 153, 2.27, true, 2); got != 7.73 {
		t.Fatalf("closing invoice's share = %v, want the rest 7.73", got)
	}
}

func TestToShipLeavesOutWhatIsInvoiced(t *testing.T) {
	for _, tc := range []struct {
		quantity, invoiced any
		want               float64
	}{{10, nil, 10}, {"10", "4", 6}, {10, 10, 0}, {10, 9.99999, 0}, {10, 12, 0}} {
		if got := ToShip(map[string]any{"quantity": tc.quantity, InvoicedField: tc.invoiced}); got != tc.want {
			t.Errorf("%v ordered, %v invoiced: %v to ship, want %v", tc.quantity, tc.invoiced, got, tc.want)
		}
	}
}
