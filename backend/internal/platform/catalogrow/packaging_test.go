package catalogrow

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func raw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPackageTiers_AllSources(t *testing.T) {
	p := &Product{
		Packaging: raw(t, map[string]any{
			"sell_by_package": true, "package_name": "Box", "units_per_package": 6, "package_price": 54,
			"inner_packages":      []any{map[string]any{"name": "10kg", "units_per_package": 10, "price": 295}},
			"additional_packages": []any{map[string]any{"package_name": "Pair", "units_per_package": 2, "package_price": 18}},
		}),
	}
	v := &ProductVariant{
		Packaging: raw(t, map[string]any{
			"inner_packages":      `[{"name":"50kg","units_per_package":50,"price":1400}]`,
			"additional_packages": []any{map[string]any{"package_name": "shadowed", "units_per_package": 3, "package_price": 9}},
		}),
		AdditionalPackages: raw(t, []any{map[string]any{"package_name": "Crate", "units_per_package": "24", "package_price": "200"}}),
	}
	tiers := PackageTiers(p, v)
	var names []string
	for _, tier := range tiers {
		names = append(names, tier.Name)
	}
	if strings.Join(names, ",") != "Box,Pair,10kg,Crate,50kg" {
		t.Fatalf("tiers = %v, want Box,Pair,10kg (product packaging), Crate (variant column wins), 50kg", names)
	}

	// An empty variant column falls back to the packaging's list.
	v.AdditionalPackages = raw(t, []any{})
	if got := PackageTiers(nil, v); len(got) != 2 || got[0].Name != "shadowed" {
		t.Fatalf("empty column: tiers = %+v", got)
	}
}

func TestBestPackageTier(t *testing.T) {
	tiers := []PackageTier{{Name: "10kg", UnitsPerPackage: 10, PackagePrice: 295}, {Name: "25kg", UnitsPerPackage: 25, PackagePrice: 720}}
	if got := BestPackageTier(tiers, 9.995); got == nil || got.Name != "10kg" {
		t.Fatalf("scale noise: got %+v", got)
	}
	if got := BestPackageTier(tiers, 30); got == nil || math.Abs(got.UnitPrice()-28.8) > 1e-9 {
		t.Fatalf("highest threshold: got %+v", got)
	}
	if got := BestPackageTier(tiers, 3); got != nil {
		t.Fatalf("below every tier: got %+v", got)
	}
}
