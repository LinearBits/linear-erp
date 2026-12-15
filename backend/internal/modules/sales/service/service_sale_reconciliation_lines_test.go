package service

import (
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestAllocateSaleLineDiscounts(t *testing.T) {
	tests := []struct {
		name   string
		gross  []float64
		client []float64
		promo  []float64
		order  float64
		want   []float64
	}{
		{name: "cart discount spread by net", gross: []float64{100, 50}, order: 15, want: []float64{10, 5}},
		{name: "client line discounts kept, remainder spread", gross: []float64{100, 100}, client: []float64{20, 0}, order: 38, want: []float64{28, 10}},
		{name: "inconsistent line discounts ignored", gross: []float64{100, 100}, client: []float64{90, 0}, order: 10, want: []float64{5, 5}},
		{name: "line discount above its line is clamped", gross: []float64{10, 90}, client: []float64{50, 0}, order: 20, want: []float64{10, 10}},
		{name: "order discount capped at subtotal", gross: []float64{10}, order: 25, want: []float64{10}},
		{name: "cents always add up", gross: []float64{10, 10, 10}, order: 10, want: []float64{3.34, 3.33, 3.33}},
		{name: "no discount", gross: []float64{10, 20}, want: []float64{0, 0}},
		{name: "promotion sits on its line, cart discount spread", gross: []float64{100, 100}, promo: []float64{20, 0}, order: 38, want: []float64{28, 10}},
		{name: "promotion after the line's own discount", gross: []float64{100, 100}, client: []float64{90, 0}, promo: []float64{20, 0}, order: 110, want: []float64{100, 10}},
		{name: "promotions scaled to the order discount", gross: []float64{100, 100}, promo: []float64{30, 10}, order: 20, want: []float64{15, 5}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := allocateSaleLineDiscounts(tc.gross, tc.client, tc.promo, tc.order, 2)
			sum := 0.0
			for i := range got {
				sum += got[i]
				if math.Abs(got[i]-tc.want[i]) > 1e-9 {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
			wantSum := 0.0
			for _, w := range tc.want {
				wantSum += w
			}
			if math.Abs(sum-wantSum) > 1e-9 {
				t.Fatalf("sum %v, want %v", sum, wantSum)
			}
		})
	}
}

// A line's booked tax is split over the rules that levied it, in cents, and
// the parts sum to the line tax.
func TestSaleLineRuleTaxes(t *testing.T) {
	levied := plugincaps.LineTax{Tax: 1.9, Rate: 19, Rules: []plugincaps.LineTaxRule{
		{RuleID: "vat", Rate: 14, Tax: 1.4}, {RuleID: "levy", Rate: 5, Tax: 0.5},
	}}
	got := saleLineRuleTaxes(levied, 1.91, 2)
	if len(got) != 2 || got[0].RuleID != "vat" || got[1].RuleID != "levy" || math.Abs(got[0].Amount+got[1].Amount-1.91) > 1e-9 {
		t.Fatalf("split = %+v", got)
	}
	if got := saleLineRuleTaxes(plugincaps.LineTax{Tax: 1, Rate: 10}, 1, 2); got != nil {
		t.Fatalf("a rate with no rule is not attributed, got %+v", got)
	}
	if got := saleLineRuleTaxes(levied, 0, 2); got != nil {
		t.Fatalf("untaxed line, got %+v", got)
	}
}
