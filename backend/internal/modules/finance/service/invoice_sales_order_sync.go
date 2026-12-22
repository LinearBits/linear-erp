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
// quantity, and the status: confirmed when none bills it, invoiced when they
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
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok || i >= len(lines) {
			continue
		}
		row[orderbilling.InvoicedField] = lines[i].Quantity - open[i]
	}
	closes := orderbilling.Closes(open)
	patch := map[string]any{"items": items}
	switch {
	case !invoicedAny:
		patch["status"], patch["converted_to_invoice"], patch["converted_invoice_id"] = "confirmed", false, nil
	case closes:
		patch["status"], patch["converted_to_invoice"] = "invoiced", true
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
	if own := strings.TrimSpace(conv.AsString(order["warehouse_id"])); own != "" {
		return stock.HoldSalesOrderStock(ctx, held, own)
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	return stock.HoldSalesOrderStock(ctx, held, settings.DefaultWarehouseID)
}
