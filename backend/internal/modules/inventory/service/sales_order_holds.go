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
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/negativestock"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HoldSalesOrderStock sets aside what a confirmed sales order still has to
// ship (plugincaps.SalesOrderStockPort): each stocked line's quantity less
// what its invoices already billed (invoiced_quantity). The holds are standing
// ones, like a draft stock transfer's, under the order's id: the till's
// release cannot free them, and the order's invoices consume them
// (IssueInvoiceStock).
func (s *DefaultService) HoldSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error {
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
	reason := "Sales order " + strings.TrimSpace(conv.AsString(order["order_number"]))
	now := time.Now()
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		for _, line := range lines {
			if err := s.holdOrderLine(txCtx, scope, orderID, reason, warehouseID, line, now); err != nil {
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
// what is available when the line may be sold below zero.
func (s *DefaultService) holdOrderLine(
	ctx context.Context,
	scope tenant.ResolvedScope,
	orderID, reason, warehouseID string,
	line invoiceStockLine,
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
		short, err := s.orderLineMaySellShort(ctx, scope, line)
		if err != nil {
			return err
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
	holds, _, err := s.reservations.ListTyped(ctx, map[string]any{
		"status": reservationStatusActive, "reference_id": orderID,
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
	}, 500, 0)
	if err != nil {
		return s.LogInfraError(ctx, "sales_order_hold.release_lookup", err)
	}
	if len(holds) == 0 {
		return nil
	}
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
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

// openOrderItems are the order's lines with what is left to ship.
func openOrderItems(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		open := conv.ToFloat64(item["quantity"]) - conv.ToFloat64(item["invoiced_quantity"])
		if open <= 0.00005 {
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
