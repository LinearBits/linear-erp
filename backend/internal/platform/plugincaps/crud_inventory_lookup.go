package plugincaps

import (
	"context"
	"errors"

	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CRUDInventoryLookup adapts platform.crud for inventory-domain reads without importing feature modules.
type CRUDInventoryLookup struct {
	crud CRUDPort
}

// errNoInventoryRow reports that no stock level or warehouse row matched.
var errNoInventoryRow = errors.New("no matching inventory row")

// NewCRUDInventoryLookup returns an InventoryLookupPort backed by CRUDPort.
func NewCRUDInventoryLookup(crud CRUDPort) InventoryLookupPort {
	return &CRUDInventoryLookup{crud: crud}
}

func (p *CRUDInventoryLookup) firstStock(ctx context.Context, filters map[string]any, event, location string) (*StockInfo, error) {
	items, _, err := p.crud.List(ctx, "StockLevel", filters, 1, 0)
	if err != nil {
		logCRUDFailure(ctx, event, location, "crud_list", err)
		return nil, err
	}
	if len(items) == 0 {
		return nil, errNoInventoryRow
	}
	return stockInfoFromRow(items[0]), nil
}

func (p *CRUDInventoryLookup) GetStockLevel(ctx context.Context, productID, warehouseID string) (*StockInfo, error) {
	return p.firstStock(ctx, map[string]any{
		"product_id": productID, "warehouse_id": warehouseID,
	}, "plugincaps.inventory.get_stock_level_failed", "plugincaps.CRUDInventoryLookup.GetStockLevel")
}

func (p *CRUDInventoryLookup) GetVariantStockLevel(ctx context.Context, productID, variantID, warehouseID string) (*StockInfo, error) {
	return p.firstStock(ctx, map[string]any{
		"product_id": productID, "variant_id": variantID, "warehouse_id": warehouseID,
	}, "plugincaps.inventory.get_variant_stock_failed", "plugincaps.CRUDInventoryLookup.GetVariantStockLevel")
}

func (p *CRUDInventoryLookup) CheckAvailability(ctx context.Context, productID string, quantity float64) (bool, error) {
	items, _, err := p.crud.List(ctx, "StockLevel", map[string]any{"product_id": productID}, 1, 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.inventory.check_availability_failed", "plugincaps.CRUDInventoryLookup.CheckAvailability", "crud_list", err)
		return false, nil
	}
	if len(items) == 0 {
		return false, nil
	}
	return crudToFloat64(items[0]["available"]) >= quantity, nil
}

func (p *CRUDInventoryLookup) GetWarehouseStocks(ctx context.Context, warehouseID string, limit int) ([]StockInfo, error) {
	items, _, err := p.crud.List(ctx, "StockLevel", map[string]any{"warehouse_id": warehouseID}, int32(limit), 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.inventory.get_warehouse_stocks_failed", "plugincaps.CRUDInventoryLookup.GetWarehouseStocks", "crud_list", err)
		return nil, err
	}
	out := make([]StockInfo, 0, len(items))
	for _, row := range items {
		out = append(out, *stockInfoFromRow(row))
	}
	return out, nil
}

func (p *CRUDInventoryLookup) ListStockLevels(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, "StockLevel", "plugincaps.inventory.list_stock_levels_failed", "plugincaps.CRUDInventoryLookup.ListStockLevels", filters, limit, offset)
}

func (p *CRUDInventoryLookup) ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	items, total, err := p.crud.ListForUpdate(ctx, "StockLevel", filters, limit, offset)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.inventory.list_stock_for_update_failed", "plugincaps.CRUDInventoryLookup.ListStockLevelsForUpdate", "crud_list_for_update", err)
		return nil, 0, err
	}
	return items, total, nil
}

func (p *CRUDInventoryLookup) ListWarehouses(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, "Warehouse", "plugincaps.inventory.list_warehouses_failed", "plugincaps.CRUDInventoryLookup.ListWarehouses", filters, limit, offset)
}

// GetDefaultWarehouseID is the company's default warehouse
// (defaultwarehouse.ID: the oldest active one).
func (p *CRUDInventoryLookup) GetDefaultWarehouseID(ctx context.Context) (string, error) {
	id, err := defaultwarehouse.ID(ctx, tenant.FromContext(ctx).CompanyID, p.ListWarehouses)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errNoInventoryRow
	}
	return id, nil
}

// ValueInventory reports no costing-engine valuation: the CRUD-backed lookup
// has no movement history to replay.
func (p *CRUDInventoryLookup) ValueInventory(context.Context, string, string) (*InventoryValuation, error) {
	return nil, nil
}

func stockInfoFromRow(row map[string]any) *StockInfo {
	available := crudToFloat64(row["available"])
	if available == 0 {
		available = crudToFloat64(row["available_qty"])
	}
	onHand := crudToFloat64(row["on_hand"])
	if onHand == 0 {
		onHand = crudToFloat64(row["on_hand_qty"])
	}
	return &StockInfo{
		ProductID:    crudStringify(row["product_id"]),
		VariantID:    crudStringify(row["variant_id"]),
		WarehouseID:  crudStringify(row["warehouse_id"]),
		OnHandQty:    onHand,
		AvailableQty: available,
	}
}

var _ InventoryLookupPort = (*CRUDInventoryLookup)(nil)
