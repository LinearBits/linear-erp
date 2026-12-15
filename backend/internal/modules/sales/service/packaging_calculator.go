package service

import (
	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
)

// catalogLineUnitPriceTyped is the catalog unit price of qty units: the
// package tier the quantity reaches (catalogrow.PackageTiers), else the
// product's or variant's unit price.
func catalogLineUnitPriceTyped(product *types.Product, variant *types.ProductVariant, qty float64) float64 {
	if t := catalogrow.BestPackageTier(catalogrow.PackageTiers(product, variant), qty); t != nil {
		return t.UnitPrice()
	}
	return baseCatalogUnitPriceTyped(product, variant)
}

func baseCatalogUnitPriceTyped(product *types.Product, variant *types.ProductVariant) float64 {
	return salesdomain.ResolveVariantCatalogUnitPrice(product, variant)
}
