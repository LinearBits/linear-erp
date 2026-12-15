package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedCatalogLookup forwards catalog lookups and keeps the existing span names.
type TracedCatalogLookup struct {
	Resolve func(context.Context) (plugincaps.CatalogLookupPort, error)
}

func (p TracedCatalogLookup) GetProduct(ctx context.Context, productID string) (*plugincaps.ProductInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.GetProduct")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetProduct(ctx, productID)
}

func (p TracedCatalogLookup) GetProductBySKU(ctx context.Context, sku string) (*plugincaps.ProductInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.GetProductBySKU")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetProductBySKU(ctx, sku)
}

func (p TracedCatalogLookup) ListProductsByCategory(ctx context.Context, categoryID string, limit int) ([]plugincaps.ProductInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListProductsByCategory")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListProductsByCategory(ctx, categoryID, limit)
}

func (p TracedCatalogLookup) ListProducts(ctx context.Context, query plugincaps.CatalogProductsQuery) (plugincaps.EntityListPage, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListProducts")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return plugincaps.EntityListPage{}, err
	}
	return port.ListProducts(ctx, query)
}

func (p TracedCatalogLookup) ListCategories(ctx context.Context, limit int) ([]map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListCategories")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListCategories(ctx, limit)
}

func (p TracedCatalogLookup) ListBrands(ctx context.Context, limit int) ([]map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListBrands")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListBrands(ctx, limit)
}

func (p TracedCatalogLookup) ListVariants(ctx context.Context, limit int) ([]map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListVariants")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListVariants(ctx, limit)
}

func (p TracedCatalogLookup) GetProductRecord(ctx context.Context, productID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.GetProductRecord")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetProductRecord(ctx, productID)
}

func (p TracedCatalogLookup) GetVariantRecord(ctx context.Context, variantID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.GetVariantRecord")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetVariantRecord(ctx, variantID)
}

func (p TracedCatalogLookup) ListProductRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListProductRecords")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListProductRecords(ctx, filters, limit, offset)
}

func (p TracedCatalogLookup) ListVariantRecords(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCatalogLookupPort.ListVariantRecords")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListVariantRecords(ctx, filters, limit, offset)
}

// CatalogLookupFromRegistry returns a CatalogLookupPort that resolves CapCatalogLookup through
// registry on every call.
func CatalogLookupFromRegistry(registry ServiceRegistry) plugincaps.CatalogLookupPort {
	return TracedCatalogLookup{Resolve: NewPort(registry, CatalogLookupCapability).Resolve}
}
