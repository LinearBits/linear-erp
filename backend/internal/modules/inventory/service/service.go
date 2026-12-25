package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// Service defines the inventory-module contract: the one stock mutation path,
// adjustments, transfers, counts, reservations, landed costs and valuation.
type Service interface {
	crud.Service
	Warehouses() crud.Service
	StockLevels() crud.Service
	ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Adjustments() crud.Service
	Reservations() crud.Service
	GoodsReceipts() crud.Service
	Movements() crud.Service
	SerialNumbers() crud.Service
	StockTransfers() crud.Service
	StockCounts() crud.Service
	Batches() crud.Service
	LandedCosts() crud.Service
	StockTransferItems() crud.Service
	StockCountItems() crud.Service
	WarehouseLevels() crud.Service

	// GetStockLevel returns the stock of a product (or one of its variants)
	// in a warehouse, zero when it has none there.
	GetStockLevel(ctx context.Context, key types.StockKey) (*types.StockLevelResponse, error)
	AvailableStockQuantity(ctx context.Context, productID string) (float64, error)
	// ProductReorderPoint is a product's low-stock level: its own reorder
	// (or minimum) level, else the company's level for products without one.
	ProductReorderPoint(ctx context.Context, productID string) float64
	AtomicStockUpdate(ctx context.Context, req types.AtomicStockUpdateRequest) (*types.AtomicStockUpdateResponse, error)
	// PickBatches chooses the batches of outgoing lines that name none
	// (plugincaps.BatchPickPort).
	PickBatches(ctx context.Context, items []types.StockUpdateItem) ([][]plugincaps.StockBatch, error)
	// PickUnits chooses the warehouse and the serial numbers or batches of a
	// line whose document names none (plugincaps.UnitPickPort).
	PickUnits(ctx context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error)
	// GetProductSupply says how many of the products their parts are enough for.
	GetProductSupply(ctx context.Context, req types.GetProductSupplyRequest) (*types.GetProductSupplyResponse, error)
	// Items made from their parts (assemblies.go).
	ListMakeableItems(ctx context.Context, req types.ListMakeableItemsRequest) (*types.ListMakeableItemsResponse, error)
	PreviewMakeItems(ctx context.Context, req types.PreviewMakeItemsRequest) (*types.PreviewMakeItemsResponse, error)
	ListMadeItems(ctx context.Context, req types.ListMadeItemsRequest) (*types.ListMadeItemsResponse, error)
	MakeItems(ctx context.Context, req types.MakeItemsRequest) (*types.MadeItems, error)
	UndoMadeItems(ctx context.Context, req types.UndoMadeItemsRequest) (*types.MadeItems, error)
	// CheckSaleStock refuses what AtomicStockUpdate would for taking an item
	// below zero on hand (plugincaps.SaleStockPort); it moves nothing.
	CheckSaleStock(ctx context.Context, req types.AtomicStockUpdateRequest) error
	AdjustStock(ctx context.Context, req types.AdjustStockRequest) (*types.AdjustStockResponse, error)
	// TakeOutReturnedGoods scraps or sends back to the supplier what a return
	// put in stock (plugincaps.ReturnedGoodsPort).
	TakeOutReturnedGoods(ctx context.Context, req plugincaps.ReturnedGoodsRequest) ([]plugincaps.ReturnedGoodsAdjustment, error)
	// Web sales invoice stock (plugincaps.InvoiceStockPort).
	IssueInvoiceStock(ctx context.Context, invoice map[string]any) error
	RestockVoidedInvoice(ctx context.Context, invoice map[string]any) error
	RestockCreditNote(ctx context.Context, note map[string]any) error
	UnstockVoidedCreditNote(ctx context.Context, note map[string]any) error
	// Sales order stock holds (plugincaps.SalesOrderStockPort).
	HoldSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error
	HoldAvailableSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error
	TrimSalesOrderStock(ctx context.Context, order map[string]any) error
	ReleaseSalesOrderStock(ctx context.Context, orderID string) error
	SalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) ([]plugincaps.SalesOrderLineStock, error)
	ShipSalesDelivery(ctx context.Context, delivery, order map[string]any) error
	ReturnSalesDelivery(ctx context.Context, delivery map[string]any) error
	LockSalesOrderStock(ctx context.Context, order map[string]any, warehouseID, documentID string) error
	KeepSetAsideBundles(ctx context.Context, order map[string]any) error
	SalesDeliveryParts(ctx context.Context, delivery map[string]any) ([]plugincaps.SalesDeliveryPart, error)
	GetInventoryHubStats(ctx context.Context, req types.GetInventoryHubStatsRequest) (*types.GetInventoryHubStatsResponse, error)
	// GetLowStockItems lists the sellable items (variants, or products without
	// variants) at or below their reorder threshold.
	GetLowStockItems(ctx context.Context, req types.GetLowStockItemsRequest) (*types.GetLowStockItemsResponse, error)

	SaveWarehouseLevels(ctx context.Context, req types.SaveWarehouseLevelsRequest) (*types.SaveWarehouseLevelsResponse, error)

	// Reservations (POS holds)
	ReserveStock(ctx context.Context, req types.ReserveStockRequest) (*types.ReserveStockResponse, error)
	ReleaseStockReservation(ctx context.Context, req types.ReserveStockRequest) (*types.ReserveStockResponse, error)

	// Transfers
	CreateStockTransfer(ctx context.Context, req types.CreateStockTransferRequest) (*types.StockTransferActionResponse, error)
	ShipStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error)
	ReceiveStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error)
	CancelStockTransfer(ctx context.Context, req types.StockTransferActionRequest) (*types.StockTransferActionResponse, error)

	// Stock counts
	CreateStockCount(ctx context.Context, req types.CreateStockCountRequest) (*types.CreateStockCountResponse, error)
	// A count worked on over time (stock_count_sheet.go).
	StartStockCount(ctx context.Context, req types.StartStockCountRequest) (*types.StartStockCountResponse, error)
	SaveStockCountLines(ctx context.Context, req types.SaveStockCountLinesRequest) (*types.SaveStockCountLinesResponse, error)
	CompleteStockCount(ctx context.Context, req types.CompleteStockCountRequest) (*types.CompleteStockCountResponse, error)
	ReopenStockCount(ctx context.Context, req types.ReopenStockCountRequest) (*types.ReopenStockCountResponse, error)
	GetStockCountSheet(ctx context.Context, req types.GetStockCountSheetRequest) (*types.GetStockCountSheetResponse, error)
	GetStockCountUnits(ctx context.Context, req types.GetStockCountUnitsRequest) (*types.GetStockCountUnitsResponse, error)
	ApproveStockCount(ctx context.Context, req types.ApproveStockCountRequest) (*types.ApproveStockCountResponse, error)
	CancelStockCount(ctx context.Context, req types.CancelStockCountRequest) (*types.CancelStockCountResponse, error)
	GetWarehouseStock(ctx context.Context, req types.GetWarehouseStockRequest) (*types.GetWarehouseStockResponse, error)

	// Valuation (on-hand at the moving weighted average cost)
	CalculateInventoryValuation(
		ctx context.Context,
		req types.CalculateInventoryValuationRequest,
	) (*types.CalculateInventoryValuationResponse, error)

	// Batches and serials: what a line can be sold with, where a batch is,
	// where it came from and went, and holding it back from sale.
	GetSellableTracking(ctx context.Context, req types.GetSellableTrackingRequest) (*types.GetSellableTrackingResponse, error)
	GetStockValueAsOf(ctx context.Context, req types.GetStockValueAsOfRequest) (*types.GetStockValueAsOfResponse, error)
	RecordStockValueDay(ctx context.Context, now time.Time) (bool, error)
	ListBatchStock(ctx context.Context, req types.ListBatchStockRequest) (*types.ListBatchStockResponse, error)
	GetBatchTrace(ctx context.Context, req types.GetBatchTraceRequest) (*types.GetBatchTraceResponse, error)
	SetBatchHold(ctx context.Context, req types.SetBatchHoldRequest) (*types.SetBatchHoldResponse, error)

	GetCOGSReport(ctx context.Context, req types.GetCOGSReportRequest) (*types.GetCOGSReportResponse, error)

	AllocateLandedCosts(ctx context.Context, req types.AllocateLandedCostsRequest) (*types.AllocateLandedCostsResponse, error)
	ReverseLandedCost(ctx context.Context, req types.ReverseLandedCostRequest) (*types.ReverseLandedCostResponse, error)
}
