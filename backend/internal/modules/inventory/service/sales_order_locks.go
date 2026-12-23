package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// LockSalesOrderStock locks the stock that changes when goods of an order come
// back and the order holds its lines again (plugincaps.SalesOrderStockPort):
// what documentID, an invoice or a delivery if any, took out of stock, what the order
// holds, and its lines where they would be held.
func (s *DefaultService) LockSalesOrderStock(ctx context.Context, order map[string]any, warehouseID, documentID string) error {
	scope, err := tenant.ResolveScope(ctx, conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		var goods []types.StockUpdateItem
		for _, reference := range []string{invoiceStockReference, deliveryStockReference} {
			if documentID == "" {
				break
			}
			moves, err := s.invoiceMovements(txCtx, scope, reference, documentID)
			if err != nil {
				return err
			}
			for _, m := range moves {
				goods = append(goods, restockItemFromMovement(m, true))
			}
		}
		items, err := decodeInvoiceItems(order["items"])
		if err != nil {
			return err
		}
		lines, err := stockLinesFromItems(items, "")
		if err != nil {
			return err
		}
		kept, err := s.setAsideBundles(txCtx, scope, conv.AsString(order["id"]))
		if err != nil {
			return err
		}
		if lines, _, err = s.expandBundles(txCtx, scope, lines, kept, true); err != nil {
			return err
		}
		holds, err := s.salesOrderHolds(txCtx, scope, strings.TrimSpace(conv.AsString(order["id"])))
		if err != nil {
			return err
		}
		if len(holds) > 0 {
			warehouseID = holds[0].WarehouseID
		} else if warehouseID = strings.TrimSpace(warehouseID); warehouseID == "" {
			if warehouseID, err = defaultwarehouse.ID(txCtx, scope.CompanyID, s.warehouses.List); err != nil {
				return err
			}
		}
		also := holdKeys(holds)
		if warehouseID != "" {
			also = append(also, lineKeys(lines, warehouseID)...)
		}
		return s.lockGoods(txCtx, scope, goods, also)
	})
}

// lockOrderGoods locks the goods a delivery or an invoice of an order is about
// to take out of stock, with what the order holds: the rest of that is freed
// after them.
func (s *DefaultService) lockOrderGoods(ctx context.Context, scope tenant.ResolvedScope, orderID string, goods []types.StockUpdateItem) error {
	if orderID == "" || s.reservations == nil {
		return nil
	}
	holds, err := s.salesOrderHolds(ctx, scope, orderID)
	if err != nil {
		return err
	}
	return s.lockGoods(ctx, scope, goods, holdKeys(holds))
}

func lineKeys(lines []invoiceStockLine, warehouseID string) []types.StockKey {
	keys := make([]types.StockKey, len(lines))
	for i, line := range lines {
		keys[i] = types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID}
	}
	return keys
}

func holdKeys(holds []types.StockReservation) []types.StockKey {
	keys := make([]types.StockKey, len(holds))
	for i, h := range holds {
		keys[i] = types.StockKey{ProductID: h.ProductID, VariantID: h.VariantID, WarehouseID: h.WarehouseID}
	}
	return keys
}
