package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedSalesLookup forwards sales lookups and keeps the existing span names.
type TracedSalesLookup struct {
	Resolve func(context.Context) (plugincaps.SalesLookupPort, error)
}

func (p TracedSalesLookup) GetSaleWithItems(ctx context.Context, tenantID, companyID, saleID string) ([]plugincaps.SaleItemInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazySalesLookupPort.GetSaleWithItems")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetSaleWithItems(ctx, tenantID, companyID, saleID)
}

func (p TracedSalesLookup) GetSale(ctx context.Context, tenantID, companyID, saleID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazySalesLookupPort.GetSale")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetSale(ctx, tenantID, companyID, saleID)
}

func (p TracedSalesLookup) ListSales(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazySalesLookupPort.ListSales")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListSales(ctx, filters, limit, offset)
}

func (p TracedSalesLookup) ListReturns(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazySalesLookupPort.ListReturns")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListReturns(ctx, filters, limit, offset)
}

func (p TracedSalesLookup) ProductSoldQuantity(ctx context.Context, tenantID, companyID, productID string) (float64, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazySalesLookupPort.ProductSoldQuantity")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return 0, 0, err
	}
	return port.ProductSoldQuantity(ctx, tenantID, companyID, productID)
}

// SalesLookupFromRegistry returns a SalesLookupPort that resolves CapSalesLookup through
// registry on every call.
func SalesLookupFromRegistry(registry ServiceRegistry) plugincaps.SalesLookupPort {
	return TracedSalesLookup{Resolve: NewPort(registry, SalesLookupCapability).Resolve}
}
