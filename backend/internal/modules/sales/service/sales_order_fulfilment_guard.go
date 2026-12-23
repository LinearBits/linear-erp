package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// clearFulfilment takes off a document's lines what only its deliveries and
// invoices record: lines and prices change before either exists, so whatever
// a client sends there is not the order's.
func clearFulfilment(doc map[string]any) {
	for _, item := range conv.ExtractItems(doc["items"]) {
		if line, ok := item.(map[string]any); ok {
			delete(line, orderbilling.DeliveredField)
			delete(line, orderbilling.DeliveredInvoicedField)
			delete(line, orderbilling.InvoicedField)
		}
	}
}

// refuseCancellingAFulfilledOrder keeps an order with a live delivery or a
// live invoice (the draft invoiceSalesOrder raised): cancelled under it, that
// draft could never be issued, and the goods would stay delivered for nothing.
func refuseCancellingAFulfilledOrder(ctx context.Context, port plugincaps.CRUDPort, order map[string]any) error {
	deliveries, _, err := port.List(ctx, entitySalesDelivery, map[string]any{
		"sales_order_id": conv.AsString(order["id"]), "company_id": conv.AsString(order["company_id"]),
		"status": map[string]any{"$in": []string{deliveryDraft, deliveryDispatched, deliveryDelivered}}, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(deliveries) > 0 {
		return apperr.Conflict(fmt.Sprintf("this sales order has delivery %s; cancel that delivery before cancelling the order", conv.AsString(deliveries[0]["delivery_number"])))
	}
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := port.List(ctx, "Invoice", map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "company_id": conv.AsString(order["company_id"]),
			"__fields": []string{"id", "invoice_number", "status"}, "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
			switch status {
			case "cancelled", "canceled", "voided", "void":
				continue
			}
			number := strings.TrimSpace(conv.AsString(row["invoice_number"]))
			if number == "" {
				number = "its " + status + " invoice"
			}
			return apperr.Conflict(fmt.Sprintf("this sales order is billed on %s; cancel that invoice before cancelling the order", number))
		}
		if len(rows) < int(pageSize) {
			return nil
		}
	}
}
