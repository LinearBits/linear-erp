package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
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

// InvoiceSalesOrderRequest issues an invoice for one sales order.
type InvoiceSalesOrderRequest struct {
	SalesOrderID string `json:"sales_order_id"`
	WarehouseID  string `json:"warehouse_id"`
}

// InvoiceSalesOrderResult names the invoice the order was fulfilled by.
type InvoiceSalesOrderResult struct {
	SalesOrderID  string `json:"sales_order_id"`
	InvoiceID     string `json:"invoice_id"`
	InvoiceNumber string `json:"invoice_number"`
	OrderNumber   string `json:"order_number"`
}

// InvoiceSalesOrder issues one sales invoice from a confirmed or processing
// order: lines, header discount and currency are copied, a warehouse is
// required when the company has more than one, and the order becomes invoiced
// only when that invoice is issued. A second open invoice is refused. Calling
// it again for an order that already has an issued invoice returns that invoice.
func (s *DefaultService) InvoiceSalesOrder(ctx context.Context, req InvoiceSalesOrderRequest) (*InvoiceSalesOrderResult, error) {
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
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
		issued, draft, err := s.openInvoicesForSalesOrder(txCtx, order)
		if err != nil {
			return err
		}
		status := strings.ToLower(strings.TrimSpace(conv.AsString(order["status"])))
		if issued != nil && (status == salesOrderInvoiced || status == salesOrderConfirmed || status == salesOrderProcessing) {
			if status != salesOrderInvoiced {
				invoiced, err := port.Update(txCtx, entitySalesOrder, id, map[string]any{"status": salesOrderInvoiced})
				if err != nil {
					return err
				}
				if err := crud.PublishStatusChange(txCtx, entitySalesOrder, id, order, invoiced); err != nil {
					return err
				}
			}
			out.InvoiceID = conv.AsString(issued["id"])
			out.InvoiceNumber = conv.AsString(issued["invoice_number"])
			return nil
		}
		if draft != nil {
			return apperr.Conflict("this sales order already has a draft invoice; issue or cancel it")
		}
		switch status {
		case salesOrderConfirmed, salesOrderProcessing, salesOrderInvoiced:
		default:
			return apperr.Conflict("only a confirmed or processing sales order can be invoiced; it is " + conv.AsString(order["status"]))
		}
		lines, err := invoiceLinesFromOrder(order["items"])
		if err != nil {
			return err
		}
		settings, err := salessettings.Load(txCtx, port, conv.AsString(order["company_id"]))
		if err != nil {
			return err
		}
		needsWarehouse, err := s.orderHasStockLines(txCtx, order, lines)
		if err != nil {
			return err
		}
		requested := strings.TrimSpace(req.WarehouseID)
		if needsWarehouse && requested == "" {
			requested = s.activeDefaultWarehouse(txCtx, order, settings.DefaultWarehouseID)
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
			// Settings > Sales & CRM: issued at once (sent), or a draft to review.
			"status": settings.OrderInvoiceStatus,
		}
		discount, err := invoiceOrderDiscount(order["discount_amount"], "sales order discount_amount")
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
		created, err := creator.Create(txCtx, payload)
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

// openInvoicesForSalesOrder returns the order's issued invoice and its draft,
// ignoring cancelled and voided invoices.
func (s *DefaultService) openInvoicesForSalesOrder(ctx context.Context, order map[string]any) (map[string]any, map[string]any, error) {
	companyID := strings.TrimSpace(conv.AsString(order["company_id"]))
	tenantID := strings.TrimSpace(conv.AsString(order["tenant_id"]))
	var draft map[string]any
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "__skip_total": true,
			"__fields": []string{"id", "invoice_number", "status", "company_id", "tenant_id"},
		}, pageSize, offset)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			if companyID != "" {
				if other := strings.TrimSpace(conv.AsString(row["company_id"])); other != "" && other != companyID {
					continue
				}
			}
			if tenantID != "" {
				if other := strings.TrimSpace(conv.AsString(row["tenant_id"])); other != "" && other != tenantID {
					continue
				}
			}
			switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
			case "cancelled", "canceled", "voided", "void":
				continue
			case "draft":
				if draft == nil {
					draft = row
				}
			default:
				return row, draft, nil
			}
		}
		if len(rows) < int(pageSize) {
			return nil, draft, nil
		}
	}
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
			"__fields": []string{"id", "product_type", "track_inventory"}, "__skip_total": true,
		}, int32(len(batch)), 0)
		if err != nil {
			return false, fmt.Errorf("load sales order products: %w", err)
		}
		if len(rows) != len(batch) {
			return false, apperr.Validation("a product on this order is no longer available")
		}
		for _, product := range rows {
			if catalogrow.ProductTracksStock(product) {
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

func invoiceLinesFromOrder(items any) ([]map[string]any, error) {
	raw := conv.ExtractItems(items)
	if len(raw) == 0 {
		return nil, apperr.Validation("the sales order has no lines")
	}
	lines := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		line, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		mapped := map[string]any{
			"quantity":   line["quantity"],
			"unit_price": line["unit_price"],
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
		if uom := strings.TrimSpace(conv.AsString(line["unit_of_measure"])); uom != "" {
			mapped["unit_of_measure"] = uom
		}
		discount, err := invoiceOrderDiscount(line["discount"], "sales order line discount")
		if err != nil {
			return nil, err
		}
		if discount != 0 {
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
		return "", apperr.Validation("the company has no active warehouse to ship the invoice's goods from")
	case 1:
		only := conv.AsString(rows[0]["id"])
		if requested != "" && requested != only {
			return "", apperr.Validation("choose an active warehouse of this company")
		}
		return only, nil
	}
	if requested == "" {
		return "", apperr.Validation("choose the warehouse the invoice's goods ship from")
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

// activeDefaultWarehouse is the company's default ship-from warehouse
// (Settings > Sales & CRM) when it is still an active warehouse of the
// order's company, else "" (the order's invoice then needs one named when
// the company has several).
func (s *DefaultService) activeDefaultWarehouse(ctx context.Context, order map[string]any, id string) string {
	if id = strings.TrimSpace(id); id == "" {
		return ""
	}
	warehouse, err := s.Repo().Get(ctx, "Warehouse", id)
	if err != nil || warehouse == nil || !conv.ToBool(warehouse["is_active"]) ||
		strings.TrimSpace(conv.AsString(warehouse["company_id"])) != strings.TrimSpace(conv.AsString(order["company_id"])) {
		return ""
	}
	return id
}
