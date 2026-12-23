package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const deliveryQuantityEpsilon = 0.00005

// SalesDeliveryLine is how much of one order line (its position on the order,
// from 0) a delivery sends.
type SalesDeliveryLine struct {
	Line     int     `json:"line"`
	Quantity float64 `json:"quantity"`
	// SerialNumbers or Batches are the units of a tracked product. A pick list
	// may leave them out; the goods cannot be sent without them.
	SerialNumbers []string              `json:"serial_numbers,omitempty"`
	Batches       []types.SaleBatchPick `json:"batches,omitempty"`
}

// deliveryPlan is what an order's lines still have to be delivered.
type deliveryPlan struct {
	items []map[string]any
	// goods are the lines of products that are handed over: not services, not
	// free text.
	goods []bool
	// planned is what other draft deliveries already pick.
	planned []float64
}

func (p deliveryPlan) open(line int) float64 {
	if !p.goods[line] {
		return 0
	}
	return money.Round(math.Max(orderbilling.ToShip(p.items[line])-p.planned[line], 0), money.MaxDecimals)
}

// planDelivery reads what the order has left to deliver, less what its draft
// deliveries other than except pick.
func (s *DefaultService) planDelivery(ctx context.Context, order map[string]any, except string) (deliveryPlan, error) {
	items, goods, err := s.orderGoods(ctx, order)
	if err != nil {
		return deliveryPlan{}, err
	}
	plan := deliveryPlan{items: items, goods: goods, planned: make([]float64, len(items))}
	drafts, err := s.orderDeliveries(ctx, order, deliveryDraft)
	if err != nil {
		return deliveryPlan{}, err
	}
	for _, d := range drafts {
		if conv.AsString(d["id"]) == except {
			continue
		}
		for _, item := range deliveryItems(d) {
			if line, ok := deliveredLine(item, len(items)); ok {
				plan.planned[line] += conv.ToFloat64(item["quantity"])
			}
		}
	}
	return plan, nil
}

// lines are the delivery's lines for what was asked, or for all that is open.
func (p deliveryPlan) lines(asked []SalesDeliveryLine) ([]map[string]any, error) {
	if len(asked) == 0 {
		for i := range p.items {
			if open := p.open(i); open > deliveryQuantityEpsilon {
				asked = append(asked, SalesDeliveryLine{Line: i, Quantity: open})
			}
		}
		if len(asked) == 0 {
			return nil, apperr.Conflict("nothing on this sales order is left to deliver")
		}
	}
	seen := make(map[int]bool, len(asked))
	out := make([]map[string]any, 0, len(asked))
	for _, a := range asked {
		if a.Line < 0 || a.Line >= len(p.items) {
			return nil, apperr.Validation(fmt.Sprintf("line %d is not on the sales order", a.Line+1))
		}
		item := p.items[a.Line]
		name := orderbilling.LineName(item, a.Line)
		switch {
		case seen[a.Line]:
			return nil, apperr.Validation(name + " is on the delivery twice")
		case !p.goods[a.Line]:
			return nil, apperr.Validation(name + " is not a product that is delivered")
		case a.Quantity <= 0 || !plugincaps.StockQuantityFitsScale(a.Quantity):
			return nil, apperr.Validation(name + " needs a quantity above zero with at most 4 decimals")
		case a.Quantity > p.open(a.Line)+deliveryQuantityEpsilon:
			return nil, apperr.Conflict(fmt.Sprintf("%s has only %s left to deliver", name, orderbilling.FormatQuantity(p.open(a.Line))))
		}
		seen[a.Line] = true
		line := map[string]any{orderbilling.LineField: a.Line, "quantity": a.Quantity}
		for _, field := range []string{"product_id", "product_name", "description", "sku"} {
			if v := strings.TrimSpace(conv.AsString(item[field])); v != "" {
				line[field] = v
			}
		}
		packs.Carry(item, line, a.Quantity)
		// Who packs the goods need not see what they sell for.
		delete(line, packs.FieldPrice)
		if v := strings.TrimSpace(conv.AsString(conv.FirstNonNil(item["variant_id"], item["product_variant_id"]))); v != "" {
			line["product_variant_id"] = v
		}
		if len(a.SerialNumbers) > 0 {
			line["serial_numbers"] = a.SerialNumbers
		}
		if len(a.Batches) > 0 {
			line["batches"] = a.Batches
		}
		out = append(out, line)
	}
	return out, nil
}

// orderGoods are the order's lines, and which of them are products that are
// handed over.
func (s *DefaultService) orderGoods(ctx context.Context, order map[string]any) ([]map[string]any, []bool, error) {
	raw := conv.ExtractItems(order["items"])
	items := make([]map[string]any, len(raw))
	ids := make([]string, 0, len(raw))
	for i, item := range raw {
		line, ok := item.(map[string]any)
		if !ok {
			return nil, nil, apperr.Validation("the sales order's lines cannot be read")
		}
		items[i] = line
		if id := strings.TrimSpace(conv.AsString(line["product_id"])); id != "" {
			ids = append(ids, id)
		}
	}
	goods := make([]bool, len(items))
	if len(ids) == 0 {
		return items, goods, nil
	}
	services := map[string]bool{}
	const batchSize = 500
	for start := 0; start < len(ids); start += batchSize {
		rows, _, err := s.Repo().List(ctx, "Product", map[string]any{
			"id": map[string]any{"$in": ids[start:min(start+batchSize, len(ids))]}, "company_id": order["company_id"],
			"__fields": []string{"id", "product_type"}, "__skip_total": true,
		}, batchSize, 0)
		if err != nil {
			return nil, nil, fmt.Errorf("load sales order products: %w", err)
		}
		for _, row := range rows {
			services[conv.AsString(row["id"])] = strings.EqualFold(strings.TrimSpace(conv.AsString(row["product_type"])), "service")
		}
	}
	for i, line := range items {
		id := strings.TrimSpace(conv.AsString(line["product_id"]))
		service, known := services[id]
		goods[i] = known && !service
	}
	return items, goods, nil
}

// orderDeliveries are the order's deliveries in the given statuses, or all
// that are not cancelled.
func (s *DefaultService) orderDeliveries(ctx context.Context, order map[string]any, statuses ...string) ([]map[string]any, error) {
	if len(statuses) == 0 {
		statuses = []string{deliveryDraft, deliveryDispatched, deliveryDelivered}
	}
	var out []map[string]any
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, entitySalesDelivery, map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "tenant_id": order["tenant_id"], "company_id": order["company_id"],
			"status": map[string]any{"$in": statuses}, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list the sales order's deliveries: %w", err)
		}
		out = append(out, rows...)
		if len(rows) < int(pageSize) {
			return out, nil
		}
	}
}

func deliveryItems(delivery map[string]any) []map[string]any {
	raw := conv.ExtractItems(delivery["items"])
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if line, ok := item.(map[string]any); ok {
			out = append(out, line)
		}
	}
	return out
}

// deliveredLine is the order line a delivery line sends.
func deliveredLine(item map[string]any, orderLines int) (int, bool) {
	line, ok := conv.AsFloat64(item[orderbilling.LineField])
	return int(line), ok && line >= 0 && int(line) < orderLines
}

func checkOrderDeliverable(order map[string]any) error {
	switch status := conv.AsString(order["status"]); status {
	case salesOrderConfirmed, salesOrderProcessing:
		return nil
	case salesOrderInvoiced:
		return apperr.Conflict("this sales order is fully invoiced, and its goods left with the invoice")
	default:
		return apperr.Conflict("only a confirmed or processing sales order can be delivered; it is " + status)
	}
}

// deliveryWarehouse is where the delivery's goods leave from: the one asked,
// else the order's. A delivery of goods that keep no stock needs none.
func (s *DefaultService) deliveryWarehouse(ctx context.Context, order map[string]any, items []map[string]any, requested string) (string, error) {
	stocked, err := s.orderHasStockLines(ctx, order, items)
	if err != nil {
		return "", err
	}
	if requested = strings.TrimSpace(requested); requested == "" && stocked {
		if requested, err = s.orderWarehouse(ctx, order); err != nil {
			return "", err
		}
	}
	return s.invoiceShipWarehouse(ctx, order, requested, stocked)
}

// dispatchDelivery sends a draft's goods with the order and the delivery
// locked: it counts them on the order's lines, takes them out of stock and
// marks the delivery dispatched.
func (s *DefaultService) dispatchDelivery(ctx context.Context, order, delivery map[string]any) (map[string]any, error) {
	if err := checkOrderDeliverable(order); err != nil {
		return nil, err
	}
	if err := s.refuseUnpaidLayaway(ctx, order); err != nil {
		return nil, err
	}
	items := deliveryItems(delivery)
	if len(items) == 0 {
		return nil, apperr.Validation("the delivery has no lines")
	}
	warehouseID, err := s.deliveryWarehouse(ctx, order, items, conv.AsString(delivery["warehouse_id"]))
	if err != nil {
		return nil, err
	}
	lines := conv.ExtractItems(order["items"])
	for _, item := range items {
		at, ok := deliveredLine(item, len(lines))
		if !ok {
			return nil, apperr.Conflict("a line of this delivery is no longer on its sales order")
		}
		line, _ := lines[at].(map[string]any)
		quantity := conv.ToFloat64(item["quantity"])
		if open := orderbilling.ToShip(line); quantity > open+deliveryQuantityEpsilon {
			return nil, apperr.Conflict(fmt.Sprintf("%s has only %s left to deliver; change the delivery before sending it",
				orderbilling.LineName(line, at), orderbilling.FormatQuantity(open)))
		}
		line[orderbilling.DeliveredField] = money.Round(conv.ToFloat64(line[orderbilling.DeliveredField])+quantity, money.MaxDecimals)
	}
	if order, err = s.saveOrderGoods(ctx, order, lines, salesOrderProcessing); err != nil {
		return nil, err
	}
	sent, err := s.moveDelivery(ctx, delivery, map[string]any{
		"status": deliveryDispatched, "dispatched_at": time.Now(), "warehouse_id": orNil(warehouseID),
		"dispatched_by_id": orNil(tenant.FromContext(ctx).UserID),
	})
	if err != nil {
		return nil, err
	}
	port, err := s.salesOrderStock(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return sent, nil
	}
	if err != nil {
		return nil, err
	}
	if err := port.ShipSalesDelivery(ctx, sent, order); err != nil {
		return nil, err
	}
	return sent, s.refreshBackorder(ctx, port, order)
}

// returnDelivery takes a sent delivery's goods back: off the order's lines and
// into the warehouse they left, where the order holds them again.
func (s *DefaultService) returnDelivery(ctx context.Context, order, delivery map[string]any) error {
	billing, err := s.salesOrderBilling(ctx, order)
	if err != nil {
		return err
	}
	if number, billed := billing.delivered[conv.AsString(delivery["id"])]; billed {
		return apperr.Conflict(fmt.Sprintf("invoice %s bills the goods of this delivery; void that invoice before cancelling the delivery", number))
	}
	lines := conv.ExtractItems(order["items"])
	for _, item := range deliveryItems(delivery) {
		at, ok := deliveredLine(item, len(lines))
		if !ok {
			continue
		}
		line, _ := lines[at].(map[string]any)
		line[orderbilling.DeliveredField] = money.Round(math.Max(conv.ToFloat64(line[orderbilling.DeliveredField])-conv.ToFloat64(item["quantity"]), 0), money.MaxDecimals)
	}
	status := conv.AsString(order["status"])
	if status == salesOrderProcessing && billing.latest == nil && !anyDelivered(lines) {
		status = salesOrderConfirmed
	}
	if order, err = s.saveOrderGoods(ctx, order, lines, status); err != nil {
		return err
	}
	port, err := s.salesOrderStock(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	warehouseID, err := s.orderWarehouse(ctx, order)
	if err != nil {
		return err
	}
	if err := port.LockSalesOrderStock(ctx, order, warehouseID, conv.AsString(delivery["id"])); err != nil {
		return err
	}
	if err := port.ReturnSalesDelivery(ctx, delivery); err != nil {
		return err
	}
	if status != salesOrderConfirmed && status != salesOrderProcessing {
		return nil
	}
	if err := port.HoldAvailableSalesOrderStock(ctx, order, warehouseID); err != nil {
		return err
	}
	return s.refreshBackorder(ctx, port, order)
}

func anyDelivered(lines []any) bool {
	for _, l := range lines {
		if line, ok := l.(map[string]any); ok && conv.ToFloat64(line[orderbilling.DeliveredField]) > deliveryQuantityEpsilon {
			return true
		}
	}
	return false
}

// saveOrderGoods writes what the order's lines had delivered and its status.
func (s *DefaultService) saveOrderGoods(ctx context.Context, order map[string]any, lines []any, status string) (map[string]any, error) {
	id := conv.AsString(order["id"])
	saved, err := s.Repo().Update(ctx, entitySalesOrder, id, map[string]any{"items": lines, "status": status})
	if err != nil {
		return nil, err
	}
	return saved, crud.PublishStatusChange(ctx, entitySalesOrder, id, order, saved)
}

// refreshBackorder records whether the order waits for stock, for a company
// that lets orders wait (Settings, Sales & CRM).
func (s *DefaultService) refreshBackorder(ctx context.Context, port plugincaps.SalesOrderStockPort, order map[string]any) error {
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	waiting := false
	if settings.AllowBackorders {
		if waiting, err = plugincaps.SalesOrderWaits(ctx, port, order); err != nil {
			return err
		}
	}
	if waiting == conv.ToBool(order["has_backorder"]) {
		return nil
	}
	_, err = s.Repo().Update(ctx, entitySalesOrder, conv.AsString(order["id"]), map[string]any{"has_backorder": waiting})
	return err
}
