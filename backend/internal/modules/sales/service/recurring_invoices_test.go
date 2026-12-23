package service

import (
	"testing"
	"time"
)

func recurringDay(t *testing.T, text string) time.Time {
	t.Helper()
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		t.Fatal(err)
	}
	return day
}

func TestNextRecurringDay(t *testing.T) {
	for _, tc := range []struct {
		name, start, frequency string
		want                   []string
	}{
		{"weekly", "2027-01-29", "weekly", []string{"2027-02-05", "2027-02-12"}},
		{"monthly", "2027-01-15", "monthly", []string{"2027-02-15", "2027-03-15"}},
		{"the 30th comes back after February", "2027-01-30", "monthly", []string{"2027-02-28", "2027-03-30"}},
		{"the last day stays the last day", "2027-02-28", "monthly", []string{"2027-03-31", "2027-04-30"}},
		{"quarterly over the year's end", "2027-08-31", "quarterly", []string{"2027-11-30", "2028-02-29", "2028-05-31"}},
		{"yearly on a leap day", "2028-02-29", "yearly", []string{"2029-02-28", "2030-02-28", "2031-02-28", "2032-02-29"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			day := recurringDay(t, tc.start)
			anchor := recurringAnchor(day, tc.frequency)
			for _, want := range tc.want {
				day = nextRecurringDay(day, tc.frequency, anchor)
				if got := day.Format(time.DateOnly); got != want {
					t.Fatalf("next is %s, want %s", got, want)
				}
			}
		})
	}
}

func TestRecurringDayFrom(t *testing.T) {
	start := recurringDay(t, "2027-01-31")
	for from, want := range map[string]string{"2027-01-31": "2027-01-31", "2027-02-01": "2027-02-28", "2027-04-15": "2027-04-30"} {
		if got := recurringDayFrom(start, recurringDay(t, from), "monthly", 31).Format(time.DateOnly); got != want {
			t.Errorf("from %s it goes on at %s, want %s", from, got, want)
		}
	}
}

// What belongs to the one invoice does not go onto the next: units that were
// shipped, the booking it billed, its worked-out amounts.
func TestRecurringLines_KeepOnlyWhatIsAskedFor(t *testing.T) {
	s := &RecurringInvoices{}
	lines, err := s.checkLines(t.Context(), []any{map[string]any{
		"product_name": "Tea", "quantity": 2.0, "unit_price": 50.0, "discount": 5.0, "discount_type": "percent",
		"subtotal": 95.0, "tax_amount": 13.3, "taxes": []any{}, "serial_numbers": []any{"S1"}, "batches": []any{},
		"sales_order_line": 0.0, "appointment_id": "a1", "ticket_type_id": "t1", "tax_rate": 14.0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	line := lines[0].(map[string]any)
	if len(line) != 5 || line["product_name"] != "Tea" || line["unit_price"] != 50.0 {
		t.Fatalf("kept %v", line)
	}
}

// A line in cases repeats in cases at the price of one. Changed in the form,
// which counts single units, it is billed by the unit.
func TestRecurringLines_InPacks(t *testing.T) {
	s := &RecurringInvoices{}
	line := func(quantity, price float64) map[string]any {
		t.Helper()
		lines, err := s.checkLines(t.Context(), []any{map[string]any{
			"description": "Cola", "quantity": quantity, "unit_price": price, "discount": 40.0,
			"unit_of_measure": "Case", "units_per_pack": 12.0, "pack_quantity": 2.0, "pack_price": 25.0,
		}})
		if err != nil {
			t.Fatal(err)
		}
		return lines[0].(map[string]any)
	}
	if kept := line(24, 25.0/12); kept["pack_quantity"] != 2.0 || kept["pack_price"] != 25.0 || kept["units_per_pack"] != 12.0 {
		t.Fatalf("kept %v", kept)
	}
	for name, changed := range map[string]map[string]any{"quantity": line(30, 25.0/12), "price": line(24, 2)} {
		if len(changed) != 4 || changed["pack_quantity"] != nil || changed["unit_of_measure"] != nil {
			t.Errorf("another %s: %v", name, changed)
		}
	}
}

func TestRecurringLines_Discounts(t *testing.T) {
	s := &RecurringInvoices{}
	for name, tc := range map[string]struct {
		discount any
		kind     string
		ok       bool
	}{
		"none":              {nil, "percent", true},
		"an amount":         {100.0, "", true},
		"a share":           {100.0, "percent", true},
		"more than all":     {101.0, "percent", false},
		"more than it asks": {100.5, "fixed", false},
		"below zero":        {-1.0, "", false},
		"another kind":      {1.0, "points", false},
	} {
		_, err := s.checkLines(t.Context(), []any{map[string]any{"description": "Rent", "quantity": 2.0, "unit_price": 50.0, "discount": tc.discount, "discount_type": tc.kind}})
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
