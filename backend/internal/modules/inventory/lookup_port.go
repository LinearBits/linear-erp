package inventory

import (
	"context"
	"strings"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/pkg/stockclassification"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NewInventoryLookupPort adapts the inventory service to plugincaps.InventoryLookupPort.
func NewInventoryLookupPort(svc inventoryservice.Service) plugincaps.InventoryLookupPort {
	return &inventoryLookupPort{svc: svc}
}

type inventoryLookupPort struct {
	svc inventoryservice.Service
}

func (p *inventoryLookupPort) GetStockLevel(ctx context.Context, productID, warehouseID string) (*plugincaps.StockInfo, error) {
	return p.GetVariantStockLevel(ctx, productID, "", warehouseID)
}

func (p *inventoryLookupPort) GetVariantStockLevel(ctx context.Context, productID, variantID, warehouseID string) (*plugincaps.StockInfo, error) {
	resp, err := p.svc.GetStockLevel(ctx, types.StockKey{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID})
	if err != nil {
		return nil, err
	}
	return toStockInfo(productID, variantID, warehouseID, resp.QuantityOnHand, resp.QuantityReserved, resp.QuantityAvailable, resp.ReorderPoint), nil
}

func (p *inventoryLookupPort) CheckAvailability(ctx context.Context, productID string, quantity float64) (bool, error) {
	available, err := p.svc.AvailableStockQuantity(ctx, productID)
	if err != nil {
		return false, err
	}
	return available >= quantity, nil
}

func (p *inventoryLookupPort) GetWarehouseStocks(ctx context.Context, warehouseID string, limit int) ([]plugincaps.StockInfo, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, _, err := p.svc.StockLevels().List(ctx, map[string]any{
		"warehouse_id": warehouseID,
	}, int32(limit), 0)
	if err != nil {
		return nil, err
	}
	ctx = inventoryservice.WithProductThresholdCache(ctx)
	out := make([]plugincaps.StockInfo, 0, len(rows))
	for _, row := range rows {
		productID, _ := row["product_id"].(string)
		out = append(out, *rowToStockInfo(row, warehouseID, p.svc.ProductReorderPoint(ctx, productID)))
	}
	return out, nil
}

func (p *inventoryLookupPort) ListStockLevels(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.svc.StockLevels().List(ctx, filters, limit, offset)
}

func (p *inventoryLookupPort) ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.svc.ListStockLevelsForUpdate(ctx, filters, limit, offset)
}

func (p *inventoryLookupPort) ListWarehouses(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.svc.Warehouses().List(ctx, filters, limit, offset)
}

// GetDefaultWarehouseID is the company's default warehouse
// (defaultwarehouse.ID: the oldest active one), the one holds, sales and
// receipts without a warehouse use.
func (p *inventoryLookupPort) GetDefaultWarehouseID(ctx context.Context) (string, error) {
	id, err := defaultwarehouse.ID(ctx, tenant.FromContext(ctx).CompanyID, p.svc.Warehouses().List)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", apperr.NotFoundMsg("no warehouse configured")
	}
	return id, nil
}

// rowToStockInfo reads a stock_levels row; the reorder point is the
// product's (stock rows carry none).
func rowToStockInfo(row map[string]any, warehouseID string, reorder float64) *plugincaps.StockInfo {
	pid, _ := row["product_id"].(string)
	variantID, _ := row["product_variant_id"].(string)
	if warehouseID == "" {
		warehouseID, _ = row["warehouse_id"].(string)
	}
	onHand := conv.ToFloat64(row["quantity_on_hand"])
	reserved := conv.ToFloat64(row["quantity_reserved"])
	available := conv.ToFloat64(row["quantity_available"])
	return toStockInfo(pid, variantID, warehouseID, onHand, reserved, available, reorder)
}

func toStockInfo(productID, variantID, warehouseID string, onHand, reserved, available, reorder float64) *plugincaps.StockInfo {
	return &plugincaps.StockInfo{
		ProductID:    productID,
		VariantID:    variantID,
		WarehouseID:  warehouseID,
		OnHandQty:    onHand,
		ReservedQty:  reserved,
		AvailableQty: available,
		ReorderPoint: reorder,
		IsLowStock:   stockclassification.IsLowStock(onHand, reorder, 0),
	}
}

// ValueInventory values the company's stock with the costing engine's
// default method, the one COGS is posted with.
func (p *inventoryLookupPort) ValueInventory(ctx context.Context, tenantID, companyID string) (*plugincaps.InventoryValuation, error) {
	resp, err := p.svc.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{
		TenantID:  tenantID,
		CompanyID: companyID,
	})
	if err != nil {
		return nil, err
	}
	out := &plugincaps.InventoryValuation{Method: resp.Method}
	out.Items = make([]plugincaps.InventoryValuationItem, 0, len(resp.Items))
	for _, item := range resp.Items {
		out.Items = append(out.Items, plugincaps.InventoryValuationItem{
			ProductID: item.ProductID,
			Quantity:  item.TotalQuantity,
			Value:     item.TotalValuation,
		})
	}
	return out, nil
}

var (
	_ plugincaps.InventoryLookupPort    = (*inventoryLookupPort)(nil)
	_ plugincaps.InventoryValuationPort = (*inventoryLookupPort)(nil)
)

// ---------------------------------------------------------------------------
// Stock write port (atomic stock updates)
// ---------------------------------------------------------------------------

// stockPort adapts the inventory service to the neutral inventory.stock
// capability so consumers (e.g. the POS plugin) can trigger transactional stock
// updates without importing this package.
type stockPort struct{ svc inventoryservice.Service }

// NewStockPort returns the inventory.stock capability provider.
func NewStockPort(svc inventoryservice.Service) plugincaps.InventoryPort { return stockPort{svc: svc} }

func (p stockPort) PostOpeningStock(ctx context.Context, req plugincaps.OpeningStockRequest) (plugincaps.OpeningStockResult, error) {
	res, err := p.svc.AdjustStock(ctx, types.AdjustStockRequest{
		TenantID:       req.TenantID,
		CompanyID:      req.CompanyID,
		ProductID:      req.ProductID,
		WarehouseID:    req.WarehouseID,
		AdjustmentType: "opening",
		Quantity:       req.Quantity,
		UnitCost:       req.UnitCost,
		Reason:         req.Reason,
	})
	if err != nil {
		return plugincaps.OpeningStockResult{}, err
	}
	return plugincaps.OpeningStockResult{PendingApproval: res.Status == "pending_approval"}, nil
}

var _ plugincaps.OpeningStockPort = stockPort{}

func (p stockPort) TakeOutReturnedGoods(ctx context.Context, req plugincaps.ReturnedGoodsRequest) ([]plugincaps.ReturnedGoodsAdjustment, error) {
	return p.svc.TakeOutReturnedGoods(ctx, req)
}

var _ plugincaps.ReturnedGoodsPort = stockPort{}

// movedSerials is a line's serials as its movement records them: trimmed,
// without blanks.
func movedSerials(serials []string) []string {
	var out []string
	for _, sn := range serials {
		if sn = strings.TrimSpace(sn); sn != "" {
			out = append(out, sn)
		}
	}
	return out
}

func (p stockPort) CheckSaleStock(ctx context.Context, req plugincaps.StockUpdateRequest) error {
	return p.svc.CheckSaleStock(ctx, types.AtomicStockUpdateRequest{
		TenantID: req.TenantID, CompanyID: req.CompanyID, Items: stockUpdateItems(req.Items),
	})
}

var _ plugincaps.SaleStockPort = stockPort{}

func (p stockPort) PickBatches(ctx context.Context, req plugincaps.StockUpdateRequest) ([][]plugincaps.StockBatch, error) {
	return p.svc.PickBatches(ctx, stockUpdateItems(req.Items))
}

var _ plugincaps.BatchPickPort = stockPort{}

func (p stockPort) PickUnits(ctx context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	return p.svc.PickUnits(ctx, req)
}

var _ plugincaps.UnitPickPort = stockPort{}

func stockUpdateItems(lines []plugincaps.StockItem) []types.StockUpdateItem {
	items := make([]types.StockUpdateItem, 0, len(lines))
	for _, it := range lines {
		items = append(items, types.StockUpdateItem{
			ProductID:        it.ProductID,
			WarehouseID:      it.WarehouseID,
			VariantID:        it.VariantID,
			QuantityChange:   it.Delta,
			MovementType:     it.MovementType,
			ReferenceID:      it.ReferenceID,
			ReferenceNumber:  it.ReferenceNumber,
			UnitCost:         it.UnitCost,
			UnitCostProvided: it.UnitCostProvided,
			ReservationRef:   it.ReservationRef,
			SerialNumbers:    movedSerials(it.SerialNumbers),
			Batches:          it.Batches,
		})
	}
	return items
}

func (p stockPort) AtomicStockUpdate(ctx context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	result, err := p.svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		TenantID:         req.TenantID,
		CompanyID:        req.CompanyID,
		Items:            stockUpdateItems(req.Items),
		MeasureValuation: req.MeasureValuation,
		MovedAt:          req.MovedAt,
		HappenedAt:       req.HappenedAt,
		SerialsLocked:    true,
	})
	if err != nil {
		return plugincaps.StockUpdateResult{}, err
	}
	return plugincaps.StockUpdateResult{ValuationChanges: result.ValuationChanges}, nil
}
