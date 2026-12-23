package inventory

import (
	"github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds inventory entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Warehouse", svc.Warehouses())
	binder.Register("StockLevel", svc.StockLevels())
	binder.Register("StockMovement", svc.Movements())
	binder.Register("GoodsReceipt", svc.GoodsReceipts())
	binder.Register("SerialNumber", svc.SerialNumbers())
	binder.Register("StockAdjustment", svc.Adjustments())
	binder.Register("StockReservation", svc.Reservations())
	binder.Register("StockTransfer", svc.StockTransfers())
	binder.Register("StockCount", svc.StockCounts())
	binder.Register("Batch", svc.Batches())
	binder.Register("LandedCost", svc.LandedCosts())
	binder.Register("StockTransferItem", svc.StockTransferItems())
	binder.Register("StockCountItem", svc.StockCountItems())
	binder.Register("ProductWarehouseSetting", svc.WarehouseLevels())
}
