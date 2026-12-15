package service

import (
	"context"
	"testing"
)

func TestNormalizeLoyaltyProgramCreate_DefaultRates(t *testing.T) {
	data := map[string]any{"name": "Rewards"}
	if err := NormalizeLoyaltyProgramCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["points_per_unit"] != 1.0 || data["redemption_rate"] != 0.01 {
		t.Fatalf("rates = %v / %v, want 1 / 0.01", data["points_per_unit"], data["redemption_rate"])
	}
	chosen := map[string]any{"name": "Plus", "points_per_unit": 2, "redemption_rate": 0.05}
	if err := NormalizeLoyaltyProgramCreate(context.Background(), chosen); err != nil {
		t.Fatal(err)
	}
	if chosen["points_per_unit"] != 2.0 || chosen["redemption_rate"] != 0.05 {
		t.Fatalf("chosen rates replaced: %v / %v", chosen["points_per_unit"], chosen["redemption_rate"])
	}
}
