package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func RegisterFunctions(registry *functions.Registry, svc Service) {
	// adjustStock records a StockAdjustment and applies it in one transaction,
	// enforcing the role's CanAdjustStock / MaxStockAdjustment limits.
	functions.RegisterTyped(registry, "adjustStock", func(ctx context.Context, req types.AdjustStockRequest) (any, error) {
		return svc.AdjustStock(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithRecord("Product", "product_id"))

	functions.RegisterTyped(registry, "getInventoryHubStats", func(ctx context.Context, req types.GetInventoryHubStatsRequest) (any, error) {
		return svc.GetInventoryHubStats(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly(), functions.WithBranchChoice())

	// getLowStockItems backs the low stock page and the dashboard low-stock
	// widgets; its product_count is the figure every screen shows (one
	// definition of "low", productfields.LowStockProductsCTE).
	functions.RegisterTyped(registry, "getLowStockItems", func(ctx context.Context, req types.GetLowStockItemsRequest) (any, error) {
		return svc.GetLowStockItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(registry, "saveWarehouseLevels", func(ctx context.Context, req types.SaveWarehouseLevelsRequest) (any, error) {
		return svc.SaveWarehouseLevels(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionEdit))

	// The till holds stock for a cart while it is rung up, and frees the hold
	// when a line is removed: whoever may sell (sale:create) places and
	// releases it. stocklevel:edit refused every cashier's add-to-cart.
	functions.RegisterTyped(registry, "reserveStock", func(ctx context.Context, req types.ReserveStockRequest) (any, error) {
		return svc.ReserveStock(ctx, req)
	}, functions.WithPermission("sale", plugincaps.ActionCreate))
	functions.RegisterTyped(registry, "releaseStockReservation", func(ctx context.Context, req types.ReserveStockRequest) (any, error) {
		return svc.ReleaseStockReservation(ctx, req)
	}, functions.WithPermission("sale", plugincaps.ActionCreate))

	functions.RegisterTyped(registry, "createStockTransfer", func(ctx context.Context, req types.CreateStockTransferRequest) (any, error) {
		return svc.CreateStockTransfer(ctx, req)
	}, functions.WithPermission("stocktransfer", plugincaps.ActionCreate), functions.WithRecord("Warehouse", "from_warehouse_id"))
	for name, action := range map[string]func(context.Context, types.StockTransferActionRequest) (*types.StockTransferActionResponse, error){
		"shipStockTransfer":    svc.ShipStockTransfer,
		"receiveStockTransfer": svc.ReceiveStockTransfer,
		"cancelStockTransfer":  svc.CancelStockTransfer,
	} {
		functions.RegisterTyped(registry, name, func(ctx context.Context, req types.StockTransferActionRequest) (any, error) {
			return action(ctx, req)
		}, functions.WithPermission("stocktransfer", plugincaps.ActionEdit),
			functions.WithLifecycle(functions.Lifecycle{Entity: "stockTransfer", IDKey: "transfer_id"}))
	}

	functions.RegisterTyped(registry, "createStockCount", func(ctx context.Context, req types.CreateStockCountRequest) (any, error) {
		return svc.CreateStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionCreate), functions.WithRecord("Warehouse", "warehouse_id"))
	registerCountSheetFunctions(registry, svc)
	functions.RegisterTyped(registry, "approveStockCount", func(ctx context.Context, req types.ApproveStockCountRequest) (any, error) {
		return svc.ApproveStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "stockCount", IDKey: "stock_count_id"}))
	functions.RegisterTyped(registry, "cancelStockCount", func(ctx context.Context, req types.CancelStockCountRequest) (any, error) {
		return svc.CancelStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "stockCount", IDKey: "stock_count_id"}))
	functions.RegisterTyped(registry, "getWarehouseStock", func(ctx context.Context, req types.GetWarehouseStockRequest) (any, error) {
		return svc.GetWarehouseStock(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly())

	// getSellableTracking is what the till and the sales forms offer for a
	// tracked line: whoever may see stock may see it.
	functions.RegisterTyped(registry, "getSellableTracking", func(ctx context.Context, req types.GetSellableTrackingRequest) (any, error) {
		return svc.GetSellableTracking(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly())
	// getProductSupply is the till's stock count of a bundle: without a
	// warehouse it covers every one of the company's.
	functions.RegisterTyped(registry, "getProductSupply", func(ctx context.Context, req types.GetProductSupplyRequest) (any, error) {
		return svc.GetProductSupply(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly(), functions.WithBranchChoice())
	functions.RegisterTyped(registry, "listMakeableItems", func(ctx context.Context, req types.ListMakeableItemsRequest) (any, error) {
		return svc.ListMakeableItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "previewMakeItems", func(ctx context.Context, req types.PreviewMakeItemsRequest) (any, error) {
		return svc.PreviewMakeItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "listMadeItems", func(ctx context.Context, req types.ListMadeItemsRequest) (any, error) {
		return svc.ListMadeItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly(), functions.WithBranchChoice())
	// Making items turns stock into other stock: the grant of an adjustment,
	// and its CanAdjustStock limit.
	functions.RegisterTyped(registry, "makeItems", func(ctx context.Context, req types.MakeItemsRequest) (any, error) {
		return svc.MakeItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithRecord("Product", "product_id"))
	functions.RegisterTyped(registry, "undoMadeItems", func(ctx context.Context, req types.UndoMadeItemsRequest) (any, error) {
		return svc.UndoMadeItems(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithRecord("Warehouse", "warehouse_id"))
	functions.RegisterTyped(registry, "listBatchStock", func(ctx context.Context, req types.ListBatchStockRequest) (any, error) {
		return svc.ListBatchStock(ctx, req)
	}, functions.WithPermission("batch", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getBatchTrace", func(ctx context.Context, req types.GetBatchTraceRequest) (any, error) {
		return svc.GetBatchTrace(ctx, req)
	}, functions.WithPermission("batch", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "setBatchHold", func(ctx context.Context, req types.SetBatchHoldRequest) (any, error) {
		return svc.SetBatchHold(ctx, req)
	}, functions.WithPermission("batch", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "batch", IDKey: "batch_id", ReasonKey: "reason",
			ActionKey: "action", Actions: []string{types.BatchHoldAction, types.BatchReleaseAction},
		}))

	// Cost of goods sold is cost data: the inventory reports grant (the
	// report page's own), not the stock view every cashier holds.
	functions.RegisterTyped(registry, "getCOGSReport", func(ctx context.Context, req types.GetCOGSReportRequest) (any, error) {
		return svc.GetCOGSReport(ctx, req)
	}, functions.WithPermission("inventory_reports", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "getStockValueAsOf", func(ctx context.Context, req types.GetStockValueAsOfRequest) (any, error) {
		return svc.GetStockValueAsOf(ctx, req)
	}, functions.WithPermission("inventory_reports", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())

	// Allocating landed costs capitalises amounts into the products' average
	// cost and posts their journal: the landed cost grant, not stock editing.
	functions.RegisterTyped(registry, "allocateLandedCosts", func(ctx context.Context, req types.AllocateLandedCostsRequest) (any, error) {
		return svc.AllocateLandedCosts(ctx, req)
	}, functions.WithPermission("landedcost", plugincaps.ActionCreate), functions.WithRecord("GoodsReceipt", "goods_receipt_id"))
	functions.RegisterTyped(registry, "reverseLandedCost", func(ctx context.Context, req types.ReverseLandedCostRequest) (any, error) {
		return svc.ReverseLandedCost(ctx, req)
	}, functions.WithPermission("landedcost", plugincaps.ActionVoid),
		functions.WithLifecycle(functions.Lifecycle{Entity: "landedCost", ReasonKey: "reason", ReasonRequired: true}))

	// An invoice's deferred stock movement inventory refused stays listed
	// until it is retried or dismissed (refused_stock.go).
	if refused, ok := svc.(refusedStockPostings); ok {
		functions.RegisterTyped(registry, "listRefusedStockPostings", func(ctx context.Context, req types.ListRefusedStockPostingsRequest) (any, error) {
			return refused.ListRefusedStockPostings(ctx, req)
		}, functions.WithPermission("stocklevel", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
		functions.RegisterTyped(registry, "retryRefusedStockPosting", func(ctx context.Context, req types.RefusedStockPostingRequest) (any, error) {
			return refused.RetryRefusedStockPosting(ctx, req)
		}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithWholeCompany(), functions.WithRecord("Warehouse", "warehouse_id"))
		functions.RegisterTyped(registry, "dismissRefusedStockPosting", func(ctx context.Context, req types.RefusedStockPostingRequest) (any, error) {
			return refused.DismissRefusedStockPosting(ctx, req)
		}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithWholeCompany(), functions.WithoutRecord())
	}
}

type refusedStockPostings interface {
	ListRefusedStockPostings(context.Context, types.ListRefusedStockPostingsRequest) ([]RefusedStockPosting, error)
	RetryRefusedStockPosting(context.Context, types.RefusedStockPostingRequest) (*RefusedStockPosting, error)
	DismissRefusedStockPosting(context.Context, types.RefusedStockPostingRequest) (*RefusedStockPosting, error)
}

// registerCountSheetFunctions registers a count that is worked on over time
// (stock_count_sheet.go). Counting and finishing are the grant of recording a
// count; sending one back to counting takes it from its approver, so it is the
// grant of deciding one.
func registerCountSheetFunctions(registry *functions.Registry, svc Service) {
	functions.RegisterTyped(registry, "startStockCount", func(ctx context.Context, req types.StartStockCountRequest) (any, error) {
		return svc.StartStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionCreate), functions.WithRecord("Warehouse", "warehouse_id"))
	functions.RegisterTyped(registry, "saveStockCountLines", func(ctx context.Context, req types.SaveStockCountLinesRequest) (any, error) {
		return svc.SaveStockCountLines(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionCreate))
	functions.RegisterTyped(registry, "completeStockCount", func(ctx context.Context, req types.CompleteStockCountRequest) (any, error) {
		return svc.CompleteStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "stockCount", IDKey: "stock_count_id"}))
	functions.RegisterTyped(registry, "reopenStockCount", func(ctx context.Context, req types.ReopenStockCountRequest) (any, error) {
		return svc.ReopenStockCount(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "stockCount", IDKey: "stock_count_id"}))
	functions.RegisterTyped(registry, "getStockCountSheet", func(ctx context.Context, req types.GetStockCountSheetRequest) (any, error) {
		return svc.GetStockCountSheet(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getStockCountUnits", func(ctx context.Context, req types.GetStockCountUnitsRequest) (any, error) {
		return svc.GetStockCountUnits(ctx, req)
	}, functions.WithPermission("stockcount", plugincaps.ActionView), functions.WithReadOnly())
}
