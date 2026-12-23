package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/defaultwarehouse"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/negativestock"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HoldSalesOrderStock sets aside what a confirmed sales order still has to
// ship (plugincaps.SalesOrderStockPort): each stocked line's quantity less
// what its deliveries and invoices already took out of stock
// (orderbilling.ToShip). The holds are standing ones, like a draft stock
// transfer's, under the order's id: the till's release cannot free them, and
// the order's deliveries and invoices consume them (ShipSalesDelivery,
// IssueInvoiceStock).
func (s *DefaultService) HoldSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error {
	return s.holdSalesOrderStock(ctx, order, warehouseID, false)
}

// HoldAvailableSalesOrderStock holds what there is of an order that waits for
// the rest (plugincaps.SalesOrderStockPort).
func (s *DefaultService) HoldAvailableSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error {
	return s.holdSalesOrderStock(ctx, order, warehouseID, true)
}

func (s *DefaultService) holdSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string, mayWait bool) error {
	orderID := strings.TrimSpace(conv.AsString(order["id"]))
	if orderID == "" {
		return apperr.Validation("sales order id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	ctx = tenant.WithScope(ctx, scope.Scope)
	items, err := decodeInvoiceItems(order["items"])
	if err != nil {
		return err
	}
	items = openOrderItems(items)
	if len(items) == 0 {
		return nil
	}
	lines, err := stockLinesFromItems(items, "")
	if err != nil {
		return err
	}
	if lines, _, err = s.expandBundles(ctx, scope, lines, nil, false); err != nil {
		return err
	}
	if lines, err = s.stockedInvoiceLines(ctx, scope.CompanyID, lines, false); err != nil || len(lines) == 0 {
		return err
	}
	if warehouseID = strings.TrimSpace(warehouseID); warehouseID == "" {
		if warehouseID, err = defaultwarehouse.ID(ctx, scope.CompanyID, s.warehouses.List); err != nil || warehouseID == "" {
			return err
		}
	}
	if mayWait {
		// Topping up goes where the order's goods were set aside already.
		if holds, err := s.salesOrderHolds(ctx, scope, orderID); err != nil {
			return err
		} else if len(holds) > 0 {
			warehouseID = holds[0].WarehouseID
		}
	}
	reason := "Sales order " + strings.TrimSpace(conv.AsString(order["order_number"]))
	now := time.Now()
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		cmds := make([]stockMutationCommand, 0, len(lines))
		for _, line := range lines {
			cmds = append(cmds, stockMutationCommand{ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID})
		}
		// Two orders of the same goods, listed the other way round, take their
		// rows in one order.
		if _, err := s.batchLockStockLevels(txCtx, scope.TenantID, scope.CompanyID, cmds); err != nil {
			return err
		}
		if err := s.lockGoods(txCtx, scope, nil, lineKeys(lines, warehouseID)); err != nil {
			return s.LogInfraError(txCtx, "sales_order_hold.lock", err)
		}
		for _, line := range lines {
			if err := s.holdOrderLine(txCtx, scope, orderID, reason, warehouseID, line, mayWait, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.invalidateHubStatsCache(ctx, scope.TenantID, scope.CompanyID)
	}
	return err
}

// holdOrderLine brings the order's hold on one line to its quantity, or to
// what is available when the line may wait for stock or be sold below zero.
func (s *DefaultService) holdOrderLine(
	ctx context.Context,
	scope tenant.ResolvedScope,
	orderID, reason, warehouseID string,
	line invoiceStockLine,
	mayWait bool,
	now time.Time,
) error {
	req := types.ReserveStockRequest{
		ProductID: line.ProductID, VariantID: line.VariantID, WarehouseID: warehouseID,
		Quantity: line.Quantity, ReservationID: orderID, Reason: reason, NoExpiry: true,
	}
	key := reservationKey(req)
	level, err := s.lockStockLevel(ctx, scope.TenantID, scope.CompanyID, key)
	if err != nil {
		return s.LogInfraError(ctx, "sales_order_hold.lock", err)
	}
	holds, err := s.activeReservationHolds(ctx, scope, key, orderID)
	if err != nil {
		return s.LogInfraError(ctx, "sales_order_hold.lookup", err)
	}
	var held float64
	for i := range holds {
		held += holds[i].Quantity
	}
	possible := held
	if level != nil {
		possible += math.Max(level.QuantityAvailable, 0)
	}
	if possible+1e-9 < line.Quantity {
		short := mayWait
		if !short {
			if short, err = s.orderLineMaySellShort(ctx, scope, line); err != nil {
				return err
			}
		}
		if !short {
			name := line.ProductID
			if p, err := s.productSnapshot(ctx, line.ProductID); err == nil && p.Name != "" {
				name = p.Name
			}
			return apperr.InsufficientStock(fmt.Sprintf(
				"Not enough stock of %s to confirm this order: %s available, %s ordered. Receive stock first, or allow selling below zero stock.",
				name, strconv.FormatFloat(possible, 'f', -1, 64), strconv.FormatFloat(line.Quantity, 'f', -1, 64)))
		}
		req.Quantity = possible
	}
	if req.Quantity <= 1e-9 {
		if held <= 0 {
			return nil
		}
		req.Quantity = held
		return s.releaseReservation(ctx, req)
	}
	_, err = s.setReservationHold(ctx, scope, req, now)
	return err
}

// orderLineMaySellShort applies the rule a sale below zero follows
// (enforceNegativeStockPolicy): the product, and the variant ordered, allow
// negative stock, and the company sells below zero.
func (s *DefaultService) orderLineMaySellShort(ctx context.Context, scope tenant.ResolvedScope, line invoiceStockLine) (bool, error) {
	product, err := s.productSnapshot(ctx, line.ProductID)
	if err != nil {
		return false, err
	}
	allowed := product.AllowNegativeStock
	if allowed && line.VariantID != "" {
		variant, err := s.variantSnapshot(ctx, stockMutationCommand{ProductID: line.ProductID, VariantID: line.VariantID})
		if err != nil {
			return false, err
		}
		allowed = variant.AllowNegativeStock
	}
	if !allowed {
		return false, nil
	}
	return negativestock.CompanyAllowsSale(ctx, s.deps.CRUD, scope.TenantID, scope.CompanyID)
}

// ReleaseSalesOrderStock frees what a sales order still holds
// (plugincaps.SalesOrderStockPort).
func (s *DefaultService) ReleaseSalesOrderStock(ctx context.Context, orderID string) error {
	orderID = strings.TrimSpace(orderID)
	if orderID == "" || s.reservations == nil {
		return nil
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	holds, err := s.salesOrderHolds(ctx, scope, orderID)
	if err != nil || len(holds) == 0 {
		return err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		cmds := make([]stockMutationCommand, 0, len(holds))
		for i := range holds {
			cmds = append(cmds, stockMutationCommand{ProductID: holds[i].ProductID, VariantID: holds[i].VariantID, WarehouseID: holds[i].WarehouseID})
		}
		if _, err := s.batchLockStockLevels(txCtx, scope.TenantID, scope.CompanyID, cmds); err != nil {
			return err
		}
		if err := s.lockGoods(txCtx, scope, nil, holdKeys(holds)); err != nil {
			return s.LogInfraError(txCtx, "sales_order_hold.lock", err)
		}
		for i := range holds {
			h := holds[i]
			if err := s.releaseReservation(txCtx, types.ReserveStockRequest{
				ProductID: h.ProductID, VariantID: h.VariantID, WarehouseID: h.WarehouseID,
				Quantity: h.Quantity, ReservationID: orderID, NoExpiry: true,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.invalidateHubStatsCache(ctx, scope.TenantID, scope.CompanyID)
	}
	return err
}

// SalesOrderStock reads the stock behind each of the order's lines
// (plugincaps.SalesOrderStockPort). A bundle has what its scarcest part allows.
func (s *DefaultService) SalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) ([]plugincaps.SalesOrderLineStock, error) {
	scope, err := tenant.ResolveScope(ctx, conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"]))
	if err != nil {
		return nil, err
	}
	items, err := decodeInvoiceItems(order["items"])
	if err != nil {
		return nil, err
	}
	if warehouseID = strings.TrimSpace(warehouseID); warehouseID == "" {
		if warehouseID, err = defaultwarehouse.ID(ctx, scope.CompanyID, s.warehouses.List); err != nil {
			return nil, err
		}
	}
	free := map[types.StockKey]plugincaps.SalesOrderLineStock{}
	holds, err := s.salesOrderHolds(ctx, scope, strings.TrimSpace(conv.AsString(order["id"])))
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.SalesOrderLineStock, len(items))
	for i, item := range items {
		out[i].Line = i
		if strings.TrimSpace(conv.AsString(item["product_id"])) == "" {
			continue
		}
		out[i].ToShip = orderbilling.ToShip(item)
		lines, err := stockLinesFromItems([]map[string]any{{
			"product_id": item["product_id"], "variant_id": item["variant_id"], "product_variant_id": item["product_variant_id"], "quantity": 1.0,
		}}, "")
		if err != nil {
			return nil, err
		}
		lines, bundles, err := s.expandBundles(ctx, scope, lines, nil, true)
		if err != nil {
			return nil, err
		}
		if lines, err = s.stockedInvoiceLines(ctx, scope.CompanyID, lines, false); err != nil {
			return nil, err
		}
		line := &out[i]
		held, covered := math.Inf(1), math.Inf(1)
		for _, part := range lines {
			key := types.StockKey{ProductID: part.ProductID, VariantID: part.VariantID}
			have, seen := free[key]
			if !seen {
				if have, err = s.orderStockOf(ctx, holds, key, warehouseID); err != nil {
					return nil, err
				}
			}
			// part.Quantity is what one unit of the line takes.
			held = math.Min(held, have.Held/part.Quantity)
			covered = math.Min(covered, (have.Held+have.Available)/part.Quantity)
			need := line.ToShip * part.Quantity
			set := math.Min(have.Held, need)
			have.Held -= set
			have.Available = math.Max(have.Available-(need-set), 0)
			free[key] = have
		}
		if len(lines) == 0 {
			continue
		}
		if len(bundles) > 0 {
			held, covered = wholeBundles(held, line.ToShip), wholeBundles(covered, line.ToShip)
		}
		line.Stocked = true
		line.Held = math.Min(money.Round(held, money.MaxDecimals), line.ToShip)
		line.Available = math.Max(money.Round(covered-held, money.MaxDecimals), 0)
	}
	return out, nil
}

// wholeBundles is how many bundles parts for units of them make, of the asked
// wanted: half the parts of a box are no half box.
func wholeBundles(units, asked float64) float64 {
	whole := math.Floor(units + 1e-9)
	if units+1e-9 >= asked {
		return math.Max(whole, asked)
	}
	return whole
}

// orderStockOf is what an order holds of an item, and what is free of it in
// the warehouse.
func (s *DefaultService) orderStockOf(ctx context.Context, holds []types.StockReservation, key types.StockKey, warehouseID string) (have plugincaps.SalesOrderLineStock, err error) {
	for _, h := range holds {
		if h.ProductID == key.ProductID && h.VariantID == key.VariantID {
			have.Held += h.Quantity
		}
	}
	if warehouseID == "" {
		return have, nil
	}
	level, err := s.GetStockLevel(ctx, types.StockKey{ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: warehouseID})
	if err != nil {
		return have, err
	}
	have.Available = math.Max(level.QuantityAvailable, 0)
	return have, nil
}

func (s *DefaultService) salesOrderHolds(ctx context.Context, scope tenant.ResolvedScope, orderID string) ([]types.StockReservation, error) {
	holds, _, err := s.reservations.ListTyped(ctx, map[string]any{
		"status": reservationStatusActive, "reference_id": orderID,
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
	}, 500, 0)
	if err != nil {
		return nil, s.LogInfraError(ctx, "sales_order_hold.release_lookup", err)
	}
	return holds, nil
}

// TrimSalesOrderStock frees what the order no longer has to ship, after an
// invoice billed part of it (plugincaps.SalesOrderStockPort).
func (s *DefaultService) TrimSalesOrderStock(ctx context.Context, order map[string]any) error {
	scope, err := tenant.ResolveScope(ctx, conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return s.trimSalesOrderHolds(txCtx, scope, order)
	})
	if err == nil {
		s.invalidateHubStatsCache(ctx, scope.TenantID, scope.CompanyID)
	}
	return err
}

// trimSalesOrderHolds frees what the order holds beyond what it still has to
// ship: goods sent from another warehouse than the one they were set aside in
// leave their hold behind.
func (s *DefaultService) trimSalesOrderHolds(ctx context.Context, scope tenant.ResolvedScope, order map[string]any) error {
	orderID := strings.TrimSpace(conv.AsString(order["id"]))
	if orderID == "" || s.reservations == nil {
		return nil
	}
	holds, err := s.salesOrderHolds(ctx, scope, orderID)
	if err != nil || len(holds) == 0 {
		return err
	}
	items, err := decodeInvoiceItems(order["items"])
	if err != nil {
		return err
	}
	lines, err := stockLinesFromItems(openOrderItems(items), "")
	if err != nil {
		return err
	}
	if lines, _, err = s.expandBundles(ctx, scope, lines, nil, true); err != nil {
		return err
	}
	if err := s.lockGoods(ctx, scope, nil, holdKeys(holds)); err != nil {
		return s.LogInfraError(ctx, "sales_order_hold.lock", err)
	}
	open := map[types.StockKey]float64{}
	for _, line := range lines {
		open[types.StockKey{ProductID: line.ProductID, VariantID: line.VariantID}] += line.Quantity
	}
	for i := range holds {
		h := holds[i]
		key := types.StockKey{ProductID: h.ProductID, VariantID: h.VariantID}
		keep := math.Min(open[key], h.Quantity)
		open[key] -= keep
		if h.Quantity-keep <= 1e-9 {
			continue
		}
		if err := s.releaseReservation(ctx, types.ReserveStockRequest{
			ProductID: h.ProductID, VariantID: h.VariantID, WarehouseID: h.WarehouseID,
			Quantity: h.Quantity - keep, ReservationID: orderID, NoExpiry: true,
		}); err != nil {
			return err
		}
	}
	return nil
}

// openOrderItems are the order's lines with what is left to ship.
func openOrderItems(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		open := orderbilling.ToShip(item)
		if open == 0 {
			continue
		}
		line := make(map[string]any, len(item))
		for k, v := range item {
			line[k] = v
		}
		line["quantity"] = open
		out = append(out, line)
	}
	return out
}
