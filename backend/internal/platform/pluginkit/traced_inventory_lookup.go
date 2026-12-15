package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedInventoryLookup forwards inventory lookups and keeps the existing span names.
type TracedInventoryLookup struct {
	Resolve func(context.Context) (plugincaps.InventoryLookupPort, error)
}

func (p TracedInventoryLookup) GetStockLevel(ctx context.Context, productID, warehouseID string) (*plugincaps.StockInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.GetStockLevel")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetStockLevel(ctx, productID, warehouseID)
}

func (p TracedInventoryLookup) GetVariantStockLevel(ctx context.Context, productID, variantID, warehouseID string) (*plugincaps.StockInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.GetVariantStockLevel")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetVariantStockLevel(ctx, productID, variantID, warehouseID)
}

func (p TracedInventoryLookup) CheckAvailability(ctx context.Context, productID string, quantity float64) (bool, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.CheckAvailability")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return false, err
	}
	return port.CheckAvailability(ctx, productID, quantity)
}

func (p TracedInventoryLookup) GetWarehouseStocks(ctx context.Context, warehouseID string, limit int) ([]plugincaps.StockInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.GetWarehouseStocks")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetWarehouseStocks(ctx, warehouseID, limit)
}

func (p TracedInventoryLookup) ListStockLevels(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.ListStockLevels")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListStockLevels(ctx, filters, limit, offset)
}

func (p TracedInventoryLookup) ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.ListStockLevelsForUpdate")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListStockLevelsForUpdate(ctx, filters, limit, offset)
}

func (p TracedInventoryLookup) ListWarehouses(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.ListWarehouses")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListWarehouses(ctx, filters, limit, offset)
}

func (p TracedInventoryLookup) GetDefaultWarehouseID(ctx context.Context) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.GetDefaultWarehouseID")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return "", err
	}
	return port.GetDefaultWarehouseID(ctx)
}

func (p TracedInventoryLookup) ValueInventory(ctx context.Context, tenantID, companyID string) (*plugincaps.InventoryValuation, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyInventoryLookupPort.ValueInventory")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ValueInventory(ctx, tenantID, companyID)
}

// InventoryLookupFromRegistry returns a InventoryLookupPort that resolves CapInventoryLookup through
// registry on every call.
func InventoryLookupFromRegistry(registry ServiceRegistry) plugincaps.InventoryLookupPort {
	return TracedInventoryLookup{Resolve: NewPort(registry, InventoryLookupCapability).Resolve}
}
