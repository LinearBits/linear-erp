package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// invoiceLinePicks are the serial numbers and batches an invoice line names.
type invoiceLinePicks struct {
	SerialNumbers []string             `json:"serial_numbers"`
	Batches       []orderbilling.Batch `json:"batches"`
}

// set writes the picks back on the line, as it had them: a line that names
// none stays without the fields.
func (p invoiceLinePicks) set(line map[string]any) {
	delete(line, "serial_numbers")
	delete(line, "batches")
	if len(p.SerialNumbers) > 0 {
		line["serial_numbers"] = p.SerialNumbers
	}
	if len(p.Batches) > 0 {
		line["batches"] = p.Batches
	}
}

// clearDeliveredGoods takes off the lines what they say they bill of delivered
// goods. Only issuing the invoice decides it: a line that claimed goods were
// delivered would keep them in stock.
func clearDeliveredGoods(doc map[string]any) error {
	for _, item := range conv.ExtractItems(doc["items"]) {
		line, ok := item.(map[string]any)
		if !ok || (line[orderbilling.DeliveriesField] == nil && line[orderbilling.DeliveredField] == nil) {
			continue
		}
		parts, err := orderbilling.LineDeliveries(line)
		if err != nil {
			return err
		}
		var picks invoiceLinePicks
		if err := conv.ToStruct(line, &picks); err != nil {
			return apperr.Validation("the serial numbers or batches of an invoice line cannot be read")
		}
		for _, p := range parts {
			picks.SerialNumbers = orderbilling.SerialsWithout(picks.SerialNumbers, p.SerialNumbers)
			picks.Batches = orderbilling.BatchesWithout(picks.Batches, p.Batches)
		}
		delete(line, orderbilling.DeliveriesField)
		delete(line, orderbilling.DeliveredField)
		picks.set(line)
	}
	return nil
}

// stampDeliveredGoods names on each line of an order's invoice what it bills
// of goods the order's deliveries sent and no issued invoice bills yet, oldest
// delivery first, with their serial numbers and batches. Inventory ships only
// the rest (IssueInvoiceStock), so the goods leave stock once whichever came
// first. A line that ships nothing itself names the warehouse its goods left
// from, which decides its cost center and where a credit note returns them.
func (s *DefaultService) stampDeliveredGoods(ctx context.Context, order, doc map[string]any, billed [][]orderbilling.Line) error {
	open, err := s.unbilledDeliveries(ctx, order, billed)
	if err != nil || len(open) == 0 {
		return err
	}
	for i, item := range conv.ExtractItems(doc["items"]) {
		line, ok := item.(map[string]any)
		if !ok {
			continue
		}
		orderLine, _ := conv.AsFloat64(line[orderbilling.LineField])
		quantity := conv.ToFloat64(line["quantity"])
		var parts []orderbilling.DeliveredPart
		if parts, open = orderbilling.BillDelivered(open, int(orderLine), quantity); len(parts) == 0 {
			continue
		}
		var picks invoiceLinePicks
		if err := conv.ToStruct(line, &picks); err != nil {
			return apperr.Validation(fmt.Sprintf("the serial numbers or batches of invoice line %d cannot be read", i+1))
		}
		sent := orderbilling.TotalQuantity(parts)
		rest := math.Max(quantity-sent, 0)
		var delivered invoiceLinePicks
		for _, p := range parts {
			delivered.SerialNumbers = append(delivered.SerialNumbers, p.SerialNumbers...)
			delivered.Batches = orderbilling.JoinBatches(delivered.Batches, p.Batches)
		}
		own := invoiceLinePicks{
			SerialNumbers: orderbilling.SerialsWithout(picks.SerialNumbers, delivered.SerialNumbers),
			Batches:       picks.Batches,
		}
		if over := batchTotal(own.Batches) - rest; over > 0.00005 {
			own.Batches = orderbilling.BatchesWithout(own.Batches, delivered.Batches)
		}
		if float64(len(own.SerialNumbers)) > rest+0.00005 || batchTotal(own.Batches) > rest+0.00005 {
			return apperr.Conflict(fmt.Sprintf(
				"%s of %s was delivered on %s after this invoice was drafted, with other units than the ones chosen here; cancel this draft and invoice the order again",
				orderbilling.FormatQuantity(sent), orderbilling.LineName(line, i), deliveryNumbers(parts)))
		}
		line[orderbilling.DeliveriesField], line[orderbilling.DeliveredField] = parts, sent
		if rest <= 0.00005 && parts[0].WarehouseID != "" {
			line["warehouse_id"] = parts[0].WarehouseID
		}
		invoiceLinePicks{
			SerialNumbers: append(delivered.SerialNumbers, own.SerialNumbers...),
			Batches:       orderbilling.JoinBatches(delivered.Batches, own.Batches),
		}.set(line)
	}
	return nil
}

// unbilledDeliveries are the lines the order's deliveries sent, oldest first,
// less what billed (its other issued invoices) already bills.
func (s *DefaultService) unbilledDeliveries(ctx context.Context, order map[string]any, billed [][]orderbilling.Line) ([]orderbilling.DeliveredPart, error) {
	anySent := false
	for _, item := range conv.ExtractItems(order["items"]) {
		if row, ok := item.(map[string]any); ok && conv.ToFloat64(row[orderbilling.DeliveredField]) > 0 {
			anySent = true
			break
		}
	}
	if !anySent {
		return nil, nil
	}
	var deliveries []map[string]any
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "SalesDelivery", map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "company_id": conv.AsString(order["company_id"]),
			"status": map[string]any{"$in": []string{"dispatched", "delivered"}}, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list the sales order's deliveries: %w", err)
		}
		deliveries = append(deliveries, rows...)
		if len(rows) < int(pageSize) {
			break
		}
	}
	slices.SortStableFunc(deliveries, func(a, b map[string]any) int {
		return cmp.Or(conv.ToTime(a["dispatched_at"]).Compare(conv.ToTime(b["dispatched_at"])),
			strings.Compare(conv.AsString(a["delivery_number"]), conv.AsString(b["delivery_number"])))
	})
	var sent []orderbilling.DeliveredPart
	for _, row := range deliveries {
		parts, err := deliveryParts(row)
		if err != nil {
			return nil, err
		}
		sent = append(sent, parts...)
	}
	var taken []orderbilling.DeliveredPart
	for _, invoice := range billed {
		for _, line := range invoice {
			taken = append(taken, line.Deliveries...)
		}
	}
	return orderbilling.Unbilled(sent, taken), nil
}

// deliveryParts are a delivery's lines, each naming the order line it sent.
func deliveryParts(delivery map[string]any) ([]orderbilling.DeliveredPart, error) {
	items := conv.ExtractItems(delivery["items"])
	out := make([]orderbilling.DeliveredPart, 0, len(items))
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("a delivery's lines cannot be read")
		}
		part := orderbilling.DeliveredPart{}
		if err := conv.ToStruct(row, &part); err != nil {
			return nil, apperr.Validation("a delivery's lines cannot be read")
		}
		orderLine, ok := conv.AsFloat64(row[orderbilling.LineField])
		if !ok {
			continue
		}
		part.OrderLine, part.Line = int(orderLine), i
		part.DeliveryID, part.DeliveryNumber = conv.AsString(delivery["id"]), conv.AsString(delivery["delivery_number"])
		part.WarehouseID = conv.AsString(delivery["warehouse_id"])
		out = append(out, part)
	}
	return out, nil
}

func deliveryNumbers(parts []orderbilling.DeliveredPart) string {
	var out []string
	for _, p := range parts {
		if len(out) == 0 || out[len(out)-1] != p.DeliveryNumber {
			out = append(out, p.DeliveryNumber)
		}
	}
	return strings.Join(out, ", ")
}

func batchTotal(batches []orderbilling.Batch) float64 {
	total := 0.0
	for _, b := range batches {
		total += b.Quantity
	}
	return total
}
