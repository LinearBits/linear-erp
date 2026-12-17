package receiving

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// publishReceiptPosted publishes a posted goods receipt as the creation of a
// GoodsReceipt (that service's created event, goods_receipt.posted), in the
// receipt's transaction. A receipt against an order also publishes the
// order's status move (purchase_order.received once nothing is left open).
func publishReceiptPosted(ctx context.Context, head receiptHead, total float64, orderStatus, newOrderStatus string) error {
	return publishReceiptPostedWithPolicy(ctx, head, total, orderStatus, newOrderStatus, nil, nil)
}

func publishReceiptPostedWithPolicy(
	ctx context.Context,
	head receiptHead,
	total float64,
	orderStatus, newOrderStatus string,
	decisions []logicinvoke.Decision,
	warnings []string,
) error {
	doc := map[string]any{
		"id":                head.ID,
		"receipt_number":    head.Number,
		"status":            "received",
		"purchase_order_id": head.PurchaseOrderID,
		"order_number":      head.PurchaseOrderNumber,
		"supplier_id":       head.SupplierID,
		"supplier_name":     head.SupplierName,
		"warehouse_id":      head.WarehouseID,
		"total":             total,
		"currency":          head.Currency,
		"bill_id":           headBillID(head),
		"received_at":       head.ReceivedAt,
	}
	if len(warnings) > 0 {
		doc["warnings"] = warnings
	}
	if raw, ok := logicinvoke.PayloadWithDecisions(doc["raw_payload"], decisions); ok {
		doc["raw_payload"] = raw
	}
	if err := crud.PublishCreated(ctx, "GoodsReceipt", head.ID, doc); err != nil {
		return err
	}
	if head.PurchaseOrderID == "" {
		return nil
	}
	order := map[string]any{
		"id":            head.PurchaseOrderID,
		"order_number":  head.PurchaseOrderNumber,
		"supplier_id":   head.SupplierID,
		"supplier_name": head.SupplierName,
	}
	before := map[string]any{"status": orderStatus}
	for k, v := range order {
		before[k] = v
	}
	order["status"] = newOrderStatus
	order["goods_receipt_id"] = head.ID
	return crud.PublishStatusChange(ctx, "PurchaseOrder", head.PurchaseOrderID, before, order)
}
