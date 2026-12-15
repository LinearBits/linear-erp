package catalog

import (
	"github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds catalog entity CRUD services onto the composition-root binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Product", svc)
	binder.Register("ProductVariant", svc.Variants())
	binder.Register("Category", svc.Categories())
	binder.Register("Brand", svc.Brands())
	binder.Register("UnitOfMeasure", svc.UnitOfMeasures())
	binder.Register("ProductAttribute", svc.ProductAttributes())
	binder.Register("PriceHistory", svc.PriceHistories())
}
