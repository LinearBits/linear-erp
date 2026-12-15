package domain

import "testing"

func TestClampDiscount_CapsAndFloor(t *testing.T) {
	tests := []struct {
		name        string
		discount    float64
		orderTotal  float64
		maxDiscount float64
		want        float64
	}{
		{"below_cap", 5, 100, 0, 5},
		{"max_discount_cap", 50, 100, 10, 10},
		{"order_total_cap", 150, 100, 0, 100},
		{"negative_to_zero", -3, 100, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClampDiscount(tt.discount, tt.orderTotal, tt.maxDiscount); got != tt.want {
				t.Fatalf("got %v want %v", got, tt.want)
			}
		})
	}
}

func TestApplyPercentage_Unit(t *testing.T) {
	if got := ApplyPercentage(200, 15); got != 30 {
		t.Fatalf("got %v", got)
	}
	if got := ApplyPercentage(0, 50); got != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestClampDiscount(t *testing.T) {
	tests := []struct {
		discount, total, max, want float64
		label                      string
	}{
		{10, 100, 0, 10, "no cap"},
		{15, 100, 10, 10, "max cap"},
		{150, 100, 0, 100, "total cap"},
		{-5, 100, 0, 0, "negative → zero"},
		{5, 100, 20, 5, "within both caps"},
	}
	for _, tc := range tests {
		got := ClampDiscount(tc.discount, tc.total, tc.max)
		if got != tc.want {
			t.Errorf(
				"[%s] ClampDiscount(%v,%v,%v) = %v; want %v",
				tc.label,
				tc.discount,
				tc.total,
				tc.max,
				got,
				tc.want,
			)
		}
	}
}

func TestApplyPercentage(t *testing.T) {
	if got := ApplyPercentage(200, 10); got != 20 {
		t.Errorf("ApplyPercentage(200, 10) = %v; want 20", got)
	}
	if got := ApplyPercentage(0, 50); got != 0 {
		t.Errorf("ApplyPercentage(0, 50) = %v; want 0", got)
	}
}

func TestComputeSimpleDiscount_UnknownType(t *testing.T) {
	got := ComputeSimpleDiscount("typo_discount", 50.0, 200.0)
	if got != 0 {
		t.Errorf("unknown discount type should return 0; got %v", got)
	}
}
