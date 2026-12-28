package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

const (
	salesOrderConfirmed  = "confirmed"
	salesOrderProcessing = "processing"
	salesOrderInvoiced   = "invoiced"
)

// orderInvoiceCreator is the finance invoice service's create. InvoiceSalesOrder
// issues through it so the invoice is priced, numbered, shipped and journaled
// by the invoice hooks. Tests substitute a fake.
type orderInvoiceCreator interface {
	Create(ctx context.Context, data map[string]any) (map[string]any, error)
}

// InvoiceSalesOrderRequest issues an invoice for one sales order: for what it
// still has open, or for Lines when given.
type InvoiceSalesOrderRequest struct {
	SalesOrderID string                  `json:"sales_order_id"`
	WarehouseID  string                  `json:"warehouse_id"`
	Lines        []InvoiceSalesOrderLine `json:"lines,omitempty"`
}

// InvoiceSalesOrderLine is how much of one order line (its position on the
// order, from 0) an invoice bills.
type InvoiceSalesOrderLine struct {
	Line     int     `json:"line"`
	Quantity float64 `json:"quantity"`
	// SerialNumbers or Batches are the units a tracked product's line ships.
	SerialNumbers []string              `json:"serial_numbers,omitempty"`
	Batches       []types.SaleBatchPick `json:"batches,omitempty"`
}

// InvoiceSalesOrderResult names the invoice the order was fulfilled by.
type InvoiceSalesOrderResult struct {
	SalesOrderID  string `json:"sales_order_id"`
	InvoiceID     string `json:"invoice_id"`
	InvoiceNumber string `json:"invoice_number"`
	OrderNumber   string `json:"order_number"`
}

// InvoiceSalesOrder raises a sales invoice from a confirmed or processing
// order for what its issued invoices left open, or for the quantities asked
// (orderbilling): each line at the order's price and its share of the line
// and order discounts, the order discount's rest on the invoice that bills the
// last of it. What the order's deliveries sent does not ship again; for the
// rest a warehouse is required when the company has more than one.
// Finance records the invoice on the order when it is issued (processing
// while part is open, invoiced once all of it is billed). An order with a
// draft invoice must issue or cancel it first. Calling it for an order with
// nothing left open returns its latest issued invoice.
func (s *DefaultService) InvoiceSalesOrder(ctx context.Context, req InvoiceSalesOrderRequest) (*InvoiceSalesOrderResult, error) {
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	return s.invoiceOrder(ctx, req, false)
}

// invoiceOrder is InvoiceSalesOrder for a caller who may. issue makes an issued
// invoice whatever the company's setting: the goods are handed over now.
func (s *DefaultService) invoiceOrder(ctx context.Context, req InvoiceSalesOrderRequest, issue bool) (*InvoiceSalesOrderResult, error) {
	id := strings.TrimSpace(req.SalesOrderID)
	if id == "" {
		return nil, apperr.Validation("sales_order_id is required")
	}
	var out InvoiceSalesOrderResult
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		locked, _, err := port.ListForUpdate(txCtx, entitySalesOrder, map[string]any{"id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound(entitySalesOrder, id)
		}
		order := locked[0]
		out.SalesOrderID = id
		out.OrderNumber = conv.AsString(order["order_number"])
		billing, err := s.salesOrderBilling(txCtx, order)
		if err != nil {
			return err
		}
		status := strings.ToLower(strings.TrimSpace(conv.AsString(order["status"])))
		if billing.latest != nil && orderbilling.Closes(billing.open) && len(req.Lines) == 0 &&
			(status == salesOrderInvoiced || status == salesOrderConfirmed || status == salesOrderProcessing) {
			if status != salesOrderInvoiced {
				invoiced, err := port.Update(txCtx, entitySalesOrder, id, map[string]any{"status": salesOrderInvoiced})
				if err != nil {
					return err
				}
				if err := crud.PublishStatusChange(txCtx, entitySalesOrder, id, order, invoiced); err != nil {
					return err
				}
			}
			out.InvoiceID = conv.AsString(billing.latest["id"])
			out.InvoiceNumber = conv.AsString(billing.latest["invoice_number"])
			return nil
		}
		if billing.draft != nil {
			return apperr.Conflict("this sales order already has a draft invoice; issue or cancel it")
		}
		switch status {
		case salesOrderConfirmed, salesOrderProcessing:
		case salesOrderInvoiced:
			return apperr.Conflict("this sales order is fully invoiced")
		default:
			return apperr.Conflict("only a confirmed or processing sales order can be invoiced; it is " + conv.AsString(order["status"]))
		}
		if err := s.refuseUnpaidLayaway(txCtx, order); err != nil {
			return err
		}
		quantities, err := invoiceQuantities(billing.open, req.Lines)
		if err != nil {
			return err
		}
		lines, err := invoiceLinesFromOrder(order["items"], quantities)
		if err != nil {
			return err
		}
		addOrderLinePicks(lines, req.Lines)
		settings, err := salessettings.Load(txCtx, port, conv.AsString(order["company_id"]))
		if err != nil {
			return err
		}
		needsWarehouse, err := s.orderHasStockLines(txCtx, order, undeliveredLines(order["items"], lines))
		if err != nil {
			return err
		}
		requested := strings.TrimSpace(req.WarehouseID)
		if needsWarehouse && requested == "" {
			if requested, err = s.orderWarehouse(txCtx, order); err != nil {
				return err
			}
		}
		warehouseID, err := s.invoiceShipWarehouse(txCtx, order, requested, needsWarehouse)
		if err != nil {
			return err
		}
		if warehouseID != "" {
			for _, line := range lines {
				if strings.TrimSpace(conv.AsString(line["product_id"])) != "" {
					line["warehouse_id"] = warehouseID
				}
			}
		}
		payload := map[string]any{
			"customer_id":    order["customer_id"],
			"customer_name":  order["customer_name"],
			"items":          lines,
			"notes":          order["notes"],
			"sales_order_id": id,
			"invoice_type":   "sales",
			// Who sold the order earns its invoices.
			salesperson.Field: order[salesperson.Field],
			// Settings > Sales & CRM: issued at once (sent), or a draft to review.
			"status": settings.OrderInvoiceStatus,
		}
		if issue {
			payload["status"] = salessettings.OrderInvoiceSent
		}
		discount, err := s.orderInvoiceDiscount(txCtx, order, billing, quantities)
		if err != nil {
			return err
		}
		if discount != 0 {
			payload["discount"] = discount
		}
		if currency := strings.TrimSpace(conv.AsString(order["currency"])); currency != "" {
			payload["currency"] = currency
		}
		terms, err := s.salesOrderPaymentTerms(txCtx, order)
		if err != nil {
			return err
		}
		payload["payment_terms"] = terms
		if warehouseID != "" {
			payload["warehouse_id"] = warehouseID
		}
		creator, err := s.salesInvoiceCreator()
		if err != nil {
			return err
		}
		created, err := creator.Create(audit.OnlyCommitted(txCtx), payload)
		if err != nil {
			return err
		}
		out.InvoiceID = conv.AsString(created["id"])
		out.InvoiceNumber = conv.AsString(created["invoice_number"])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *DefaultService) salesInvoiceCreator() (orderInvoiceCreator, error) {
	if s.orderInvoiceCreator != nil {
		return s.orderInvoiceCreator, nil
	}
	svc := crud.Get("Invoice")
	if svc == nil {
		return nil, apperr.ServiceUnavailable("invoice service is not registered")
	}
	return svc, nil
}

// orderBilling is what a sales order's invoices have billed so far.
type orderBilling struct {
	lines []orderbilling.Line
	// open is what each order line has left to invoice.
	open []float64
	// discount is the order discount the issued invoices carried.
	discount float64
	// latest is the order's latest issued invoice, draft its draft.
	latest, draft map[string]any
	// delivered names, by delivery, an issued invoice that bills its goods.
	delivered map[string]string
}

// salesOrderBilling reads the order's invoices (cancelled and voided ones
// aside): the issued ones bill it, a draft bills nothing yet.
func (s *DefaultService) salesOrderBilling(ctx context.Context, order map[string]any) (orderBilling, error) {
	out := orderBilling{delivered: map[string]string{}}
	var err error
	if out.lines, err = orderbilling.ParseLines(order["items"]); err != nil {
		return out, err
	}
	companyID := strings.TrimSpace(conv.AsString(order["company_id"]))
	tenantID := strings.TrimSpace(conv.AsString(order["tenant_id"]))
	var issued [][]orderbilling.Line
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "__skip_total": true,
			"__fields": []string{"id", "invoice_number", "status", "company_id", "tenant_id", "items", "discount", "issued_at"},
		}, pageSize, offset)
		if err != nil {
			return out, err
		}
		for _, row := range rows {
			if other := strings.TrimSpace(conv.AsString(row["company_id"])); companyID != "" && other != "" && other != companyID {
				continue
			}
			if other := strings.TrimSpace(conv.AsString(row["tenant_id"])); tenantID != "" && other != "" && other != tenantID {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
			case "cancelled", "canceled", "voided", "void":
				continue
			case "draft":
				if out.draft == nil {
					out.draft = row
				}
				continue
			}
			lines, err := orderbilling.ParseLines(row["items"])
			if err != nil {
				return out, err
			}
			issued = append(issued, lines)
			for _, line := range lines {
				for _, part := range line.Deliveries {
					out.delivered[part.DeliveryID] = conv.AsString(row["invoice_number"])
				}
			}
			out.discount += math.Max(0, conv.ToFloat64(row["discount"]))
			if out.latest == nil || conv.AsString(row["issued_at"]) > conv.AsString(out.latest["issued_at"]) {
				out.latest = row
			}
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	out.open = orderbilling.Remaining(out.lines, issued)
	return out, nil
}

// undeliveredLines are the invoice lines that still take goods out of stock:
// those that bill more than the order's deliveries sent and no invoice bills.
func undeliveredLines(orderItems any, lines []map[string]any) []map[string]any {
	items := conv.ExtractItems(orderItems)
	out := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		if at, ok := deliveredLine(line, len(items)); ok {
			item, _ := items[at].(map[string]any)
			if conv.ToFloat64(line["quantity"]) <= orderbilling.DeliveredNotInvoiced(item)+deliveryQuantityEpsilon {
				continue
			}
		}
		out = append(out, line)
	}
	return out
}

// invoiceQuantities is how much of each order line the invoice bills: what
// is open, or what was asked, within what is open.
func invoiceQuantities(open []float64, asked []InvoiceSalesOrderLine) ([]float64, error) {
	out := make([]float64, len(open))
	if len(asked) == 0 {
		copy(out, open)
	} else {
		for _, a := range asked {
			if a.Line < 0 || a.Line >= len(open) {
				return nil, apperr.Validation(fmt.Sprintf("line %d is not on the sales order", a.Line+1))
			}
			if a.Quantity < 0 {
				return nil, apperr.Validation(fmt.Sprintf("line %d needs a quantity of zero or more", a.Line+1))
			}
			if a.Quantity > open[a.Line]+0.00005 {
				return nil, apperr.Validation(fmt.Sprintf("line %d has only %s left to invoice", a.Line+1, strconv.FormatFloat(math.Max(open[a.Line], 0), 'f', -1, 64)))
			}
			out[a.Line] += a.Quantity
		}
	}
	for _, q := range out {
		if q > 0.00005 {
			return out, nil
		}
	}
	return nil, apperr.Validation("nothing on this sales order is left to invoice")
}

// addOrderLinePicks puts the serials and batches asked for each order line on
// the invoice line that bills it.
func addOrderLinePicks(lines []map[string]any, asked []InvoiceSalesOrderLine) {
	for _, line := range lines {
		for _, a := range asked {
			if line[orderbilling.LineField] != a.Line {
				continue
			}
			if len(a.SerialNumbers) > 0 {
				picked, _ := line["serial_numbers"].([]string)
				line["serial_numbers"] = append(picked, a.SerialNumbers...)
			}
			if len(a.Batches) > 0 {
				picked, _ := line["batches"].([]types.SaleBatchPick)
				line["batches"] = append(picked, a.Batches...)
			}
		}
	}
}

// orderInvoiceDiscount is the invoice's share of the order discount
// (orderbilling.HeaderDiscount).
func (s *DefaultService) orderInvoiceDiscount(ctx context.Context, order map[string]any, billing orderBilling, quantities []float64) (float64, error) {
	total, err := invoiceOrderDiscount(order["discount_amount"], "sales order discount_amount")
	if err != nil || total == 0 {
		return total, err
	}
	var d int
	if currency := strings.TrimSpace(conv.AsString(order["currency"])); currency != "" {
		d = money.Decimals(currency)
	} else {
		pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(order["company_id"]), "")
		if err != nil {
			return 0, err
		}
		d = pricing.Decimals
	}
	orderNet, invoiceNet := 0.0, 0.0
	after := make([]float64, len(billing.open))
	for i, l := range billing.lines {
		orderNet += l.Net(d)
		if quantities[i] > 0 {
			invoiceNet += l.NetFor(quantities[i], d)
		}
		after[i] = billing.open[i] - quantities[i]
	}
	return orderbilling.HeaderDiscount(total, orderNet, invoiceNet, billing.discount, orderbilling.Closes(after), d), nil
}

func (s *DefaultService) orderHasStockLines(ctx context.Context, order map[string]any, lines []map[string]any) (bool, error) {
	productIDs := make([]string, 0, len(lines))
	seen := make(map[string]bool, len(lines))
	for _, line := range lines {
		if id := strings.TrimSpace(conv.AsString(line["product_id"])); id != "" && !seen[id] {
			seen[id] = true
			productIDs = append(productIDs, id)
		}
	}
	const batchSize = 500
	for start := 0; start < len(productIDs); start += batchSize {
		batch := productIDs[start:min(start+batchSize, len(productIDs))]
		rows, _, err := s.Repo().List(ctx, "Product", map[string]any{
			"id": map[string]any{"$in": batch}, "company_id": order["company_id"],
			"include_archived": true,
			"__fields":         []string{"id", "product_type", "track_inventory"}, "__skip_total": true,
		}, int32(len(batch)), 0)
		if err != nil {
			return false, fmt.Errorf("load sales order products: %w", err)
		}
		if len(rows) != len(batch) {
			return false, apperr.Validation("a product on this order is no longer available")
		}
		for _, product := range rows {
			// A bundle ships its parts.
			if catalogrow.ProductTracksStock(product) || catalogrow.IsBundle(product) {
				return true, nil
			}
		}
	}
	return false, nil
}

func invoiceOrderDiscount(raw any, field string) (float64, error) {
	if raw == nil {
		return 0, nil
	}
	discount, ok := conv.AsFloat64(raw)
	if !ok {
		return 0, apperr.Validation(field + " must be a finite number")
	}
	return discount, nil
}

// invoiceLinesFromOrder bills quantities[i] of order line i (nil: all of
// it), stamped with the order line it bills, its fixed discount prorated.
func invoiceLinesFromOrder(items any, quantities []float64) ([]map[string]any, error) {
	raw := conv.ExtractItems(items)
	if len(raw) == 0 {
		return nil, apperr.Validation("the sales order has no lines")
	}
	parsed, err := orderbilling.ParseLines(raw)
	if err != nil {
		return nil, err
	}
	lines := make([]map[string]any, 0, len(raw))
	for i, item := range raw {
		line, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		quantity := parsed[i].Quantity
		if quantities != nil {
			if quantity = quantities[i]; quantity <= 0.00005 {
				continue
			}
		}
		mapped := map[string]any{
			"quantity":             quantity,
			"unit_price":           line["unit_price"],
			orderbilling.LineField: i,
		}
		if productID := strings.TrimSpace(conv.AsString(line["product_id"])); productID != "" {
			mapped["product_id"] = productID
		}
		if name := strings.TrimSpace(conv.AsString(line["product_name"])); name != "" {
			mapped["product_name"] = name
		}
		if desc := strings.TrimSpace(conv.AsString(line["description"])); desc != "" {
			mapped["description"] = desc
		}
		if sku := strings.TrimSpace(conv.AsString(line["sku"])); sku != "" {
			mapped["sku"] = sku
		}
		packs.Carry(line, mapped, quantity)
		if _, err := invoiceOrderDiscount(line["discount"], "sales order line discount"); err != nil {
			return nil, err
		}
		if discount := parsed[i].DiscountFor(quantity); discount != 0 {
			mapped["discount"] = discount
		}
		if discountType := strings.TrimSpace(conv.AsString(line["discount_type"])); discountType != "" {
			mapped["discount_type"] = discountType
		}
		if variant := strings.TrimSpace(conv.AsString(conv.FirstNonNil(line["variant_id"], line["product_variant_id"]))); variant != "" {
			mapped["variant_id"] = variant
		}
		if strings.TrimSpace(conv.AsString(mapped["product_id"])) == "" &&
			strings.TrimSpace(conv.AsString(mapped["description"])+conv.AsString(mapped["product_name"])) == "" {
			return nil, apperr.Validation("each line needs a product or a description")
		}
		lines = append(lines, mapped)
	}
	return lines, nil
}

// invoiceShipWarehouse is the warehouse the order's goods leave from. A
// company with one active warehouse uses it. A company with several must name
// one. An order with no product lines does not ship.
func (s *DefaultService) invoiceShipWarehouse(ctx context.Context, order map[string]any, requested string, needsWarehouse bool) (string, error) {
	if !needsWarehouse {
		return "", nil
	}
	tenantID := strings.TrimSpace(conv.AsString(order["tenant_id"]))
	companyID := strings.TrimSpace(conv.AsString(order["company_id"]))
	rows, _, err := s.Repo().List(ctx, "Warehouse", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "is_active": true, "__skip_total": true,
	}, 2, 0)
	if err != nil {
		return "", err
	}
	switch len(rows) {
	case 0:
		return "", apperr.Validation("the company has no active warehouse to ship the goods from")
	case 1:
		only := conv.AsString(rows[0]["id"])
		if requested != "" && requested != only {
			return "", apperr.Validation("choose an active warehouse of this company")
		}
		return only, nil
	}
	if requested == "" {
		return "", apperr.Validation("choose the warehouse the goods ship from")
	}
	warehouse, err := s.Repo().Get(ctx, "Warehouse", requested)
	if err != nil {
		return "", err
	}
	if warehouse == nil || !conv.ToBool(warehouse["is_active"]) ||
		strings.TrimSpace(conv.AsString(warehouse["company_id"])) != companyID {
		return "", apperr.Validation("choose an active warehouse of this company")
	}
	return requested, nil
}

// salesOrderPaymentTerms are the terms the order's invoice falls due by: the
// order's own, else salessettings.ResolvePaymentTerms (the customer's, else
// the company default, else Net 30).
func (s *DefaultService) salesOrderPaymentTerms(ctx context.Context, order map[string]any) (string, error) {
	if terms := strings.TrimSpace(conv.AsString(order["payment_terms"])); terms != "" {
		return terms, nil
	}
	return salessettings.ResolvePaymentTerms(ctx, s.Repo(), conv.AsString(order["company_id"]), conv.AsString(order["customer_id"]))
}

// activeDefaultWarehouse is id when it is still an active warehouse of the
// order's company, else "" (the order's invoice then needs one named when
// the company has several).
func (s *DefaultService) activeDefaultWarehouse(ctx context.Context, order map[string]any, id string) (string, error) {
	if id = strings.TrimSpace(id); id == "" {
		return "", nil
	}
	warehouse, err := s.Repo().Get(ctx, "Warehouse", id)
	if err != nil && !apperr.IsClientStatus(err) {
		return "", fmt.Errorf("read warehouse %s: %w", id, err)
	}
	if err != nil || warehouse == nil || !conv.ToBool(warehouse["is_active"]) ||
		strings.TrimSpace(conv.AsString(warehouse["company_id"])) != strings.TrimSpace(conv.AsString(order["company_id"])) {
		//nolint:nilerr // intentional fallback/not-found return
		return "", nil
	}
	return id, nil
}
