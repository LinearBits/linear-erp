package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// syncSalesOrderBilling records on the order what its issued invoices
// (except exclude, an invoice being voided) bill: each line's invoiced
// quantity, how much of that its deliveries had sent, and the status:
// confirmed when none bills it and nothing was delivered, invoiced when they
// bill every line, processing in between. latest is the invoice just issued,
// linked as the order's invoice. Once the order is fully invoiced its leftover
// stock holds are released; rehold (a voided invoice) holds its open lines
// again.
func (s *DefaultService) syncSalesOrderBilling(ctx context.Context, order map[string]any, exclude, latest string, rehold bool) error {
	orderID := conv.AsString(order["id"])
	lines, err := orderbilling.ParseLines(order["items"])
	if err != nil {
		return err
	}
	billed, _, err := s.issuedOrderInvoiceLines(ctx, order, exclude)
	if err != nil {
		return err
	}
	open := orderbilling.Remaining(lines, billed)
	items := conv.ExtractItems(order["items"])
	invoicedAny := len(billed) > 0
	fromDeliveries := make([]float64, len(lines))
	for _, invoice := range billed {
		for _, line := range invoice {
			if line.OrderLine >= 0 && line.OrderLine < len(lines) {
				fromDeliveries[line.OrderLine] += orderbilling.TotalQuantity(line.Deliveries)
			}
		}
	}
	deliveredAny := false
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok || i >= len(lines) {
			continue
		}
		row[orderbilling.InvoicedField] = lines[i].Quantity - open[i]
		if conv.ToFloat64(row[orderbilling.DeliveredField]) > 0 {
			deliveredAny = true
			row[orderbilling.DeliveredInvoicedField] = fromDeliveries[i]
		}
	}
	closes := orderbilling.Closes(open)
	patch := map[string]any{"items": items}
	switch {
	case !invoicedAny:
		patch["status"], patch["converted_to_invoice"], patch["converted_invoice_id"] = "confirmed", false, nil
		if deliveredAny {
			patch["status"] = "processing"
		}
	case closes:
		patch["status"], patch["converted_to_invoice"] = "invoiced", true
		if conv.ToBool(order["has_backorder"]) {
			patch["has_backorder"] = false
		}
	default:
		patch["status"], patch["converted_to_invoice"] = "processing", false
	}
	if latest = strings.TrimSpace(latest); latest != "" && invoicedAny {
		patch["converted_invoice_id"] = latest
	}
	if _, err := s.Repo().Update(ctx, "SalesOrder", orderID, patch); err != nil {
		return fmt.Errorf("record sales order invoicing: %w", err)
	}
	stock, err := pluginkit.Resolve[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if closes {
		return stock.ReleaseSalesOrderStock(ctx, orderID)
	}
	if !rehold {
		return nil
	}
	held := make(map[string]any, len(order))
	for k, v := range order {
		held[k] = v
	}
	held["items"] = items
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	warehouseID := strings.TrimSpace(conv.AsString(order["warehouse_id"]))
	if warehouseID == "" {
		warehouseID = settings.DefaultWarehouseID
	}
	if !settings.AllowBackorders {
		return stock.HoldSalesOrderStock(ctx, held, warehouseID)
	}
	if err := stock.HoldAvailableSalesOrderStock(ctx, held, warehouseID); err != nil {
		return err
	}
	waits, err := plugincaps.SalesOrderWaits(ctx, stock, held)
	if err != nil {
		return err
	}
	if _, err := s.Repo().Update(ctx, "SalesOrder", orderID, map[string]any{"has_backorder": waits}); err != nil {
		return fmt.Errorf("record the sales order's backorder: %w", err)
	}
	return nil
}
