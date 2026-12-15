package domain

import (
	"math"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// variantCatalogUnitPrice applies a variant's pricing_mode like the frontend
// resolveVariantPrice: "extra" adds price_extra to the product price, "fixed"
// uses the variant price, and "same" (or no mode) uses the product price.
func variantCatalogUnitPrice(productPrice float64, pricingMode string, variantPrice, priceExtra float64) float64 {
	switch pricingMode {
	case "extra":
		return math.Max(0, productPrice+priceExtra)
	case "fixed":
		if variantPrice > 0 {
			return variantPrice
		}
		return productPrice
	default:
		return productPrice
	}
}

// ResolveVariantCatalogUnitPrice returns the catalog unit price for a variant line.
func ResolveVariantCatalogUnitPrice(product *types.Product, variant *types.ProductVariant) float64 {
	productPrice := 0.0
	if product != nil {
		productPrice = product.Price
	}
	if variant == nil {
		return productPrice
	}
	return variantCatalogUnitPrice(productPrice, variant.PricingMode, variant.Price, variant.PriceExtra)
}

// ResolveVariantCatalogUnitPriceFromMaps is the map-based counterpart of
// ResolveVariantCatalogUnitPrice, used where the caller has raw DB rows
// rather than typed structs.
func ResolveVariantCatalogUnitPriceFromMaps(productRow, variantRow map[string]any) float64 {
	productPrice := 0.0
	if productRow != nil {
		productPrice = conv.ToFloat64(productRow["price"])
	}
	if variantRow == nil {
		return productPrice
	}
	pricingMode, _ := variantRow["pricing_mode"].(string)
	return variantCatalogUnitPrice(productPrice, pricingMode,
		conv.ToFloat64(variantRow["price"]), conv.ToFloat64(variantRow["price_extra"]))
}
