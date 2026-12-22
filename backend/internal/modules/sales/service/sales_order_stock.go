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
// and other orders cannot sell what the order promised. Its invoice ships the
// held stock (inventory consumes the holds). It runs in the status change's
// transaction. Without the inventory app nothing is held.
func (s *DefaultService) salesOrderStockMove(ctx context.Context, order map[string]any, from, to string) error {
	from, to = strings.ToLower(strings.TrimSpace(from)), strings.ToLower(strings.TrimSpace(to))
	holding := func(status string) bool { return status == salesOrderConfirmed || status == salesOrderProcessing }
	switch {
	case holding(to) && !holding(from):
	case to == salesOrderCancelled && holding(from):
	default:
		return nil
	}
	port, err := s.salesOrderStock(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if to == salesOrderCancelled {
		return port.ReleaseSalesOrderStock(ctx, conv.AsString(order["id"]))
	}
	warehouseID, err := s.orderWarehouse(ctx, order)
	if err != nil {
		return err
	}
	return port.HoldSalesOrderStock(ctx, order, warehouseID)
}

// orderWarehouse is where the order's goods are set aside and ship from
// unless a delivery or an invoice names another: the order's own warehouse,
// else the company's default one (Settings, Sales & CRM), else "".
func (s *DefaultService) orderWarehouse(ctx context.Context, order map[string]any) (string, error) {
	if own := s.activeDefaultWarehouse(ctx, order, conv.AsString(order["warehouse_id"])); own != "" {
		return own, nil
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return "", err
	}
	return s.activeDefaultWarehouse(ctx, order, settings.DefaultWarehouseID), nil
}

func (s *DefaultService) salesOrderStock(ctx context.Context) (plugincaps.SalesOrderStockPort, error) {
	if s.deps.Registry == nil {
		return nil, fmt.Errorf("no registry: %w", plugincaps.ErrCapabilityUnavailable)
	}
	return pluginkit.Resolve[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
}
