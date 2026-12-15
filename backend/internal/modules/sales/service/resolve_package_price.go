package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// catalogPriceSource names where a catalog unit price came from.
func catalogPriceSource(product *types.Product, variant *types.ProductVariant, catalogUnit float64) string {
	base := baseCatalogUnitPriceTyped(product, variant)
	if money.ToMinor(catalogUnit, money.MaxDecimals) != money.ToMinor(base, money.MaxDecimals) {
		return "package_tier"
	}
	if variant != nil && strings.TrimSpace(variant.ID) != "" {
		return "variant"
	}
	return "base_price"
}
