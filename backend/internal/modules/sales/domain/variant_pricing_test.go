package domain

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

func TestResolveVariantCatalogUnitPrice(t *testing.T) {
	product := &types.Product{Price: 500}

	tests := []struct {
		name    string
		variant *types.ProductVariant
		want    float64
	}{
		{
			name:    "nil variant uses product price",
			variant: nil,
			want:    500,
		},
		{
			name:    "same mode ignores variant price",
			variant: &types.ProductVariant{PricingMode: "same", Price: 370},
			want:    500,
		},
		{
			name:    "fixed mode uses variant price",
			variant: &types.ProductVariant{PricingMode: "fixed", Price: 370},
			want:    370,
		},
		{
			name:    "extra mode adds price_extra",
			variant: &types.ProductVariant{PricingMode: "extra", PriceExtra: 25},
			want:    525,
		},
		{
			name:    "no mode uses product price even when the variant has a price",
			variant: &types.ProductVariant{Price: 370},
			want:    500,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveVariantCatalogUnitPrice(product, tt.variant)
			if got != tt.want {
				t.Fatalf("ResolveVariantCatalogUnitPrice() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveVariantCatalogUnitPriceFromMaps_sameMode(t *testing.T) {
	productRow := map[string]any{"price": 17.0}
	variantRow := map[string]any{
		"price":        30.0,
		"pricing_mode": "same",
		"price_extra":  0.0,
	}
	got := ResolveVariantCatalogUnitPriceFromMaps(productRow, variantRow)
	if got != 17 {
		t.Fatalf("got %v, want 17", got)
	}
}
