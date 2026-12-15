package service

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

func productWithPackaging(price float64, packaging any) *types.Product {
	raw, err := json.Marshal(packaging)
	if err != nil {
		panic(err)
	}
	return &types.Product{Price: price, Packaging: raw}
}

func TestCatalogLineUnitPrice_InnerPackagesUsesThresholdTier(t *testing.T) {
	product := productWithPackaging(32, map[string]any{
		"inner_packages": []any{
			map[string]any{"name": "10kg", "units_per_package": float64(10), "price": float64(295)},
			map[string]any{"name": "25kg", "units_per_package": float64(25), "price": float64(720)},
		},
	})
	u := catalogLineUnitPriceTyped(product, nil, 25)
	want := 720.0 / 25.0
	if math.Abs(u-want) > 1e-6 {
		t.Fatalf("catalogLineUnitPriceTyped = %v, want %v (28.8)", u, want)
	}
}

func TestCatalogLineUnitPrice_PackagingJSONBytes(t *testing.T) {
	product := productWithPackaging(32, map[string]any{
		"inner_packages": []any{
			map[string]any{"name": "25kg", "units_per_package": float64(25), "price": float64(720)},
		},
	})
	u := catalogLineUnitPriceTyped(product, nil, 25)
	want := 720.0 / 25.0
	if math.Abs(u-want) > 1e-6 {
		t.Fatalf("catalogLineUnitPriceTyped = %v, want %v", u, want)
	}
}

// Below the tier's quantity the unit price applies.
func TestCatalogLineUnitPrice_BelowTierQuantity(t *testing.T) {
	product := productWithPackaging(32, map[string]any{
		"inner_packages": []any{
			map[string]any{"name": "10kg", "units_per_package": float64(10), "price": float64(295)},
		},
	})
	if u := catalogLineUnitPriceTyped(product, nil, 3); math.Abs(u-32) > 1e-6 {
		t.Fatalf("catalogLineUnitPriceTyped = %v, want 32", u)
	}
}

func TestCatalogLineUnitPrice_InnerPackagesJSONString(t *testing.T) {
	inner := `[{"name":"10kg","units_per_package":10,"price":295}]`
	product := productWithPackaging(32, map[string]any{
		"inner_packages": inner,
	})
	u := catalogLineUnitPriceTyped(product, nil, 10)
	want := 295.0 / 10.0
	if math.Abs(u-want) > 1e-6 {
		t.Fatalf("catalogLineUnitPriceTyped = %v, want %v (29.5)", u, want)
	}
}
