package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// GetSalesOrderFulfilmentRequest names the order, and the warehouse its goods
// would leave from (the order's when left out).
type GetSalesOrderFulfilmentRequest struct {
	SalesOrderID string `json:"sales_order_id"`
	WarehouseID  string `json:"warehouse_id"`
}

// SalesOrderFulfilmentLine is how far one order line has got.
type SalesOrderFulfilmentLine struct {
	Line             int     `json:"line"`
	ProductID        string  `json:"product_id"`
	ProductVariantID string  `json:"product_variant_id"`
	Name             string  `json:"name"`
	SKU              string  `json:"sku"`
	UnitOfMeasure    string  `json:"unit_of_measure"`
	Ordered          float64 `json:"ordered"`
	Delivered        float64 `json:"delivered"`
	// ShippedWithInvoices left stock with an invoice that no delivery preceded.
	ShippedWithInvoices float64 `json:"shipped_with_invoices"`
	Invoiced            float64 `json:"invoiced"`
	// DeliveredNotInvoiced is what the next invoice bills without shipping.
	DeliveredNotInvoiced float64 `json:"delivered_not_invoiced"`
	// Picking is on draft deliveries.
	Picking float64 `json:"picking"`
	// ToDeliver is what a new delivery can still pick.
	ToDeliver float64 `json:"to_deliver"`
	// Stocked is false when the line takes nothing out of stock; the three
	// quantities below are then zero.
	Stocked   bool    `json:"stocked"`
	SetAside  float64 `json:"set_aside"`
	Available float64 `json:"available"`
	// Waiting has no stock set aside for it.
	Waiting float64 `json:"waiting"`
}

// SalesOrderFulfilmentDelivery is one delivery of the order.
type SalesOrderFulfilmentDelivery struct {
	ID             string  `json:"id"`
	DeliveryNumber string  `json:"delivery_number"`
	Status         string  `json:"status"`
	WarehouseID    string  `json:"warehouse_id"`
	Carrier        string  `json:"carrier"`
	TrackingNumber string  `json:"tracking_number"`
	Quantity       float64 `json:"quantity"`
	DispatchedAt   any     `json:"dispatched_at"`
	DeliveredAt    any     `json:"delivered_at"`
}

// SalesOrderFulfilment is an order's goods: what was ordered, delivered and
// invoiced, and what is still to go. It carries no prices.
type SalesOrderFulfilment struct {
	SalesOrderID string                         `json:"sales_order_id"`
	Status       string                         `json:"status"`
	WarehouseID  string                         `json:"warehouse_id"`
	HasBackorder bool                           `json:"has_backorder"`
	Lines        []SalesOrderFulfilmentLine     `json:"lines"`
	Deliveries   []SalesOrderFulfilmentDelivery `json:"deliveries"`
}

// GetSalesOrderFulfilment reads how far an order's goods have got.
func (s *DefaultService) GetSalesOrderFulfilment(ctx context.Context, req GetSalesOrderFulfilmentRequest) (*SalesOrderFulfilment, error) {
	id := strings.TrimSpace(req.SalesOrderID)
	if id == "" {
		return nil, apperr.Validation("sales_order_id is required")
	}
	order, err := s.Repo().Get(ctx, entitySalesOrder, id)
	if err != nil {
		return nil, err
	}
	if order == nil || (s.auth != nil && !s.auth.PassesDataScope(ctx, entitySalesOrder, order)) {
		return nil, apperr.NotFound(entitySalesOrder, id)
	}
	plan, err := s.planDelivery(ctx, order, "")
	if err != nil {
		return nil, err
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	if warehouseID == "" {
		if warehouseID, err = s.orderWarehouse(ctx, order); err != nil {
			return nil, err
		}
	}
	stock := make([]plugincaps.SalesOrderLineStock, len(plan.items))
	port, err := s.salesOrderStock(ctx)
	if err == nil {
		stock, err = port.SalesOrderStock(ctx, order, warehouseID)
	} else if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	status := conv.AsString(order["status"])
	open := status == salesOrderConfirmed || status == salesOrderProcessing
	out := &SalesOrderFulfilment{
		SalesOrderID: id, Status: status, WarehouseID: warehouseID, HasBackorder: conv.ToBool(order["has_backorder"]),
		Lines: make([]SalesOrderFulfilmentLine, 0, len(plan.items)), Deliveries: []SalesOrderFulfilmentDelivery{},
	}
	for i, item := range plan.items {
		if !plan.goods[i] {
			continue
		}
		line := SalesOrderFulfilmentLine{
			Line: i, ProductID: conv.AsString(item["product_id"]),
			ProductVariantID: conv.AsString(conv.FirstNonNil(item["variant_id"], item["product_variant_id"])),
			Name:             orderbilling.LineName(item, i), SKU: conv.AsString(item["sku"]), UnitOfMeasure: packs.OwnUnit(item),
			Ordered: conv.ToFloat64(item["quantity"]), Delivered: conv.ToFloat64(item[orderbilling.DeliveredField]),
			ShippedWithInvoices: orderbilling.ShippedByInvoices(item), Invoiced: conv.ToFloat64(item[orderbilling.InvoicedField]),
			DeliveredNotInvoiced: orderbilling.DeliveredNotInvoiced(item), Picking: plan.planned[i],
			Stocked: stock[i].Stocked, Available: stock[i].Available,
		}
		if open {
			line.ToDeliver, line.SetAside, line.Waiting = plan.open(i), stock[i].Held, stock[i].Waiting()
		}
		out.Lines = append(out.Lines, line)
	}
	deliveries, err := s.orderDeliveries(ctx, order, deliveryDraft, deliveryDispatched, deliveryDelivered, deliveryCancelled)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(deliveries, func(a, b map[string]any) int {
		return strings.Compare(conv.AsString(a["delivery_number"]), conv.AsString(b["delivery_number"]))
	})
	for _, d := range deliveries {
		quantity := 0.0
		for _, item := range deliveryItems(d) {
			quantity += conv.ToFloat64(item["quantity"])
		}
		out.Deliveries = append(out.Deliveries, SalesOrderFulfilmentDelivery{
			ID: conv.AsString(d["id"]), DeliveryNumber: conv.AsString(d["delivery_number"]), Status: conv.AsString(d["status"]),
			WarehouseID: conv.AsString(d["warehouse_id"]), Carrier: conv.AsString(d["carrier"]),
			TrackingNumber: conv.AsString(d["tracking_number"]), Quantity: quantity,
			DispatchedAt: d["dispatched_at"], DeliveredAt: d["delivered_at"],
		})
	}
	return out, nil
}
