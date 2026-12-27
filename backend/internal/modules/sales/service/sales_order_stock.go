package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// salesOrderStockMove sets a sales order's stock aside when it is confirmed
// and frees it when a confirmed or processing order is cancelled, so the till
// and other orders cannot sell what the order promised. Its deliveries and
// invoices ship the held stock (inventory consumes the holds). It runs in the status change's
// transaction. Without the inventory app nothing is held. A company that lets
// orders wait for stock confirms one that is short of it: the order holds what
// there is, and patch marks it as waiting for the rest.
func (s *DefaultService) salesOrderStockMove(ctx context.Context, order, patch map[string]any, from, to string) error {
	from, to = strings.ToLower(strings.TrimSpace(from)), strings.ToLower(strings.TrimSpace(to))
	holding := func(status string) bool { return status == salesOrderConfirmed || status == salesOrderProcessing }
	switch {
	case holding(to) && !holding(from):
	case to == salesOrderCancelled && holding(from):
	default:
		return nil
	}
	resolve := s.salesOrderStock
	if to == salesOrderCancelled {
		resolve = s.heldOrderStock
	}
	port, err := resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if to == salesOrderCancelled {
		if conv.ToBool(order["has_backorder"]) {
			patch["has_backorder"] = false
		}
		return port.ReleaseSalesOrderStock(ctx, conv.AsString(order["id"]))
	}
	warehouseID, err := s.orderWarehouse(ctx, order)
	if err != nil {
		return err
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	if !settings.AllowBackorders {
		return port.HoldSalesOrderStock(ctx, order, warehouseID)
	}
	if err := port.HoldAvailableSalesOrderStock(ctx, order, warehouseID); err != nil {
		return err
	}
	patch["has_backorder"], err = plugincaps.SalesOrderWaits(ctx, port, order)
	return err
}

// orderWarehouse is where the order's goods are set aside and ship from
// unless a delivery or an invoice names another: the order's own warehouse,
// else the company's default one (Settings, Sales & CRM), else "".
func (s *DefaultService) orderWarehouse(ctx context.Context, order map[string]any) (string, error) {
	if own, err := s.activeDefaultWarehouse(ctx, order, conv.AsString(order["warehouse_id"])); err != nil || own != "" {
		return own, err
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return "", err
	}
	return s.activeDefaultWarehouse(ctx, order, settings.DefaultWarehouseID)
}

func (s *DefaultService) salesOrderStock(ctx context.Context) (plugincaps.SalesOrderStockPort, error) {
	if s.deps.Registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.Resolve[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
}

// heldOrderStock is salesOrderStock for letting go of what an order holds and
// taking back what it sent, also while the inventory app is off.
func (s *DefaultService) heldOrderStock(ctx context.Context) (plugincaps.SalesOrderStockPort, error) {
	if s.deps.Registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.ResolveToUndo[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
}
