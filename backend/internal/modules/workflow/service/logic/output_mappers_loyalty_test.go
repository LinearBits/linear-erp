package logic

import (
	"reflect"
	"testing"
)

func TestMapLoyaltyCalculateOutput(t *testing.T) {
	input := map[string]any{"amount": 100.0, "customer_tier": "gold"}
	cases := map[string]struct {
		answer, want map[string]any
	}{
		"no answer is one point per unit": {
			answer: map[string]any{},
			want:   map[string]any{"points_earned": 100.0, "multiplier": 1.0, "tier": "gold"},
		},
		"a multiplier": {
			answer: map[string]any{"multiplier": 2.5},
			want:   map[string]any{"points_earned": 250.0, "multiplier": 2.5, "tier": "gold"},
		},
		"a multiplier of zero gives none": {
			answer: map[string]any{"multiplier": 0},
			want:   map[string]any{"points_earned": 0.0, "multiplier": 0.0, "tier": "gold"},
		},
		"a number of points wins over the multiplier": {
			answer: map[string]any{"multiplier": 2.0, "points_earned": 40, "tier": "silver"},
			want:   map[string]any{"points_earned": 40.0, "multiplier": 2.0, "tier": "silver", "points_fixed": true},
		},
		"no points at all": {
			answer: map[string]any{"points_earned": 0},
			want:   map[string]any{"points_earned": 0.0, "multiplier": 1.0, "tier": "gold", "points_fixed": true},
		},
		"what is below zero does not count": {
			answer: map[string]any{"multiplier": -2, "points_earned": -5},
			want:   map[string]any{"points_earned": 100.0, "multiplier": 1.0, "tier": "gold"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := mapLoyaltyCalculateOutput(input, tc.answer); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}
