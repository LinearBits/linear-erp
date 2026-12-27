package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// syncSalesOrderBilling brings an order in step with its invoices
// (writeSalesOrderBilling) and tells of it. The company's rules may refuse that
// an order becomes invoiced; one that is open again follows from the void of its
// invoice, which they have judged.
func (s *DefaultService) syncSalesOrderBilling(ctx context.Context, order map[string]any, exclude, latest string, rehold bool) error {
	if err := s.writeSalesOrderBilling(ctx, order, exclude, latest, rehold); err != nil {
		return err
	}
	if rehold {
		ctx = rulehooks.Settled(ctx)
	}
	return s.announce(ctx, "SalesOrder", conv.AsString(order["id"]), "", order, nil)
}

// writeSalesOrderBilling records on the order what its issued invoices
// (except exclude, an invoice being voided) bill: each line's invoiced
// quantity, how much of that its deliveries had sent, and the status:
// confirmed when none bills it and nothing was delivered, invoiced when they
// bill every line, processing in between. latest is the invoice just issued,
// linked as the order's invoice. The order then holds no more than it still
// has to ship, and nothing once it is fully invoiced; rehold (a voided invoice)
// sets its open lines aside again.
func (s *DefaultService) writeSalesOrderBilling(ctx context.Context, order map[string]any, exclude, latest string, rehold bool) error {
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
	items := slices.Clone(conv.ExtractItems(order["items"]))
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
		row = maps.Clone(row)
		items[i] = row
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
	resolve := s.salesOrderStock
	if closes {
		resolve = s.heldOrderStock
	}
	stock, err := resolve(ctx)
	if err != nil || stock == nil {
		return err
	}
	if closes {
		return stock.ReleaseSalesOrderStock(ctx, orderID)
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
	if rehold {
		// The goods a void brings back may be promised to someone else by now, or
		// lie in another warehouse: the order holds what there is.
		err = stock.HoldAvailableSalesOrderStock(ctx, held, orderHoldWarehouse(order, settings))
	} else {
		err = stock.TrimSalesOrderStock(ctx, held)
	}
	if err != nil || !settings.AllowBackorders {
		return err
	}
	waits, err := plugincaps.SalesOrderWaits(ctx, stock, held)
	if err != nil || waits == conv.ToBool(order["has_backorder"]) {
		return err
	}
	if _, err := s.Repo().Update(ctx, "SalesOrder", orderID, map[string]any{"has_backorder": waits}); err != nil {
		return fmt.Errorf("record the sales order's backorder: %w", err)
	}
	return nil
}

// lockOrderStock locks the stock that changes when a voided invoice of the
// order brings its goods back and the order holds its open lines again.
func (s *DefaultService) lockOrderStock(ctx context.Context, order map[string]any, invoiceID string) error {
	if order == nil {
		return nil
	}
	stock, err := s.salesOrderStock(ctx)
	if err != nil || stock == nil {
		return err
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	return stock.LockSalesOrderStock(ctx, order, orderHoldWarehouse(order, settings), invoiceID)
}

// orderHoldWarehouse is where an order's goods are set aside: its own
// warehouse, else the company's default for sales.
func orderHoldWarehouse(order map[string]any, settings salessettings.Settings) string {
	if own := strings.TrimSpace(conv.AsString(order["warehouse_id"])); own != "" {
		return own
	}
	return settings.DefaultWarehouseID
}

// salesOrderStock is inventory's stock of sales orders, nil without the
// inventory app.
func (s *DefaultService) salesOrderStock(ctx context.Context) (plugincaps.SalesOrderStockPort, error) {
	stock, err := pluginkit.Resolve[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	return stock, err
}

// heldOrderStock is salesOrderStock for letting go of what an order holds, also
// while the inventory app is off.
func (s *DefaultService) heldOrderStock(ctx context.Context) (plugincaps.SalesOrderStockPort, error) {
	stock, err := pluginkit.ResolveToUndo[plugincaps.SalesOrderStockPort](ctx, s.deps.Registry, plugincaps.CapSalesOrderStock)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil
	}
	return stock, err
}
