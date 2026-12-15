package stockclassification

import "testing"

func TestIsLowStock(t *testing.T) {
	tests := []struct {
		name    string
		onHand  float64
		reorder float64
		safety  float64
		wantLow bool
	}{
		{"out of stock", 0, 10, 5, true},
		{"at reorder", 10, 10, 0, true},
		{"below reorder", 5, 10, 0, true},
		{"above reorder", 15, 10, 0, false},
		{"below safety only", 3, 0, 5, true},
		{"healthy", 20, 10, 5, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLowStock(tc.onHand, tc.reorder, tc.safety); got != tc.wantLow {
				t.Fatalf("IsLowStock(%v,%v,%v) = %v, want %v", tc.onHand, tc.reorder, tc.safety, got, tc.wantLow)
			}
		})
	}
}
