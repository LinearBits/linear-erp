package packs

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

func TestPacksUnits(t *testing.T) {
	for name, tc := range map[string]struct {
		p    Packs
		want float64
		bad  bool
	}{
		"cases":             {Packs{"Case", 12, 10}, 120, false},
		"half a case":       {Packs{"Case", 12, 0.5}, 6, false},
		"grams kept in kg":  {Packs{"Gram", 0.001, 250}, 0.25, false},
		"an uneven size":    {Packs{"Pound", 0.453592, 3}, 1.3608, false},
		"no name":           {Packs{"", 12, 1}, 12, true},
		"nothing in it":     {Packs{"Case", 0, 1}, 0, true},
		"less than counted": {Packs{"Milligram", 0.000001, 1}, 0, true},
		"too many decimals": {Packs{"Case", 12, 1.23456}, 14.8147, true},
		"past what is kept": {Packs{"Pallet", 1e9, 100}, 1e11, true},
		"a negative number": {Packs{"Case", 12, -1}, -12, true},
	} {
		if got := tc.p.Units(); got != tc.want {
			t.Errorf("%s: %v units, want %v", name, got, tc.want)
		}
		if err := tc.p.Check(); (err != nil) != tc.bad {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := (Packs{"Case", 12, 10}).CheckUnits(120); err != nil {
		t.Error(err)
	}
	if err := (Packs{"Case", 24, 10}).CheckUnits(120); err == nil {
		t.Error("a quantity for another pack size must be refused")
	}
}

// The money of a line is packs times the price of one: the rounded unit
// price would drift, and binary fractions would lose the half cent.
func TestAmountDoesNotDrift(t *testing.T) {
	line := map[string]any{FieldQuantity: 100.0, FieldSize: 7.0, FieldPrice: 10.0, "quantity": 700.0, "unit_price": 1.4286}
	if got := Gross(line); got != 1000 {
		t.Errorf("100 packs at 10 = %v", got)
	}
	if got := money.Round(Amount(3, 0.335), 2); got != 1.01 {
		t.Errorf("3 x 0.335 = %v, want 1.01", got)
	}
	if got := Gross(map[string]any{"quantity": 4.0, "unit_price": 2.5}); got != 10 {
		t.Errorf("a line by the unit = %v", got)
	}
}

func TestCarry(t *testing.T) {
	line := map[string]any{FieldUnit: "Case", FieldSize: 12.0, FieldQuantity: 2.5, FieldPrice: 24.0}
	for quantity, want := range map[float64]any{30: 2.5, 24: 2.0, 12: 1.0, 10: nil, 18: nil} {
		part := map[string]any{"quantity": quantity, FieldUnit: "Case"}
		Carry(line, part, quantity)
		if part[FieldQuantity] != want || (want == nil) != (part[FieldUnit] == nil) {
			t.Errorf("%v units: %v", quantity, part)
		}
	}
	part := map[string]any{}
	Carry(map[string]any{FieldUnit: "kg"}, part, 3)
	if part[FieldUnit] != "kg" || part[FieldQuantity] != nil {
		t.Errorf("a line by the unit keeps its unit: %v", part)
	}
}

func TestPrinted(t *testing.T) {
	if q, u, p := Printed(map[string]any{FieldUnit: "Case", FieldSize: 12.0, FieldQuantity: 10.0, FieldPrice: 24.0, "quantity": 120.0, "unit_price": 2.0}); q != 10 || u != "Case of 12" || p != 24 {
		t.Errorf("%v %q %v", q, u, p)
	}
	if q, u, p := Printed(map[string]any{FieldUnit: "kg", "quantity": 1.5, "unit_price": 2.0}); q != 1.5 || u != "kg" || p != 2 {
		t.Errorf("%v %q %v", q, u, p)
	}
}
