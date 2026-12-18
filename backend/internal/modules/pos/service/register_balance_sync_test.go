package service

import "testing"

func TestCashMovementRegisterDelta(t *testing.T) {
	tests := []struct {
		movementType string
		amount       float64
		want         float64
	}{
		{"cash_in", 100, 100},
		{"pay_in", 50, 50},
		{"overage", 2, 2},
		{"drop", 100, -100},
		{"refund", 20, -20},
		{"expense", 40, -40},
		{"tip_payout", 5, -5},
		{"commission_payout", 12, -12},
		{"shortage", 2, -2},
		{"in", 50, 0},
		{"", 15, 0},
	}
	for _, tc := range tests {
		got := cashMovementRegisterDelta(tc.movementType, tc.amount)
		if got != tc.want {
			t.Fatalf("%s: want %v got %v", tc.movementType, tc.want, got)
		}
	}
}
