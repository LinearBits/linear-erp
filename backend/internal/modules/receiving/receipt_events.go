package receiving

import (
	"context"
	"maps"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// publishReceiptPosted publishes a posted goods receipt as the creation of a
// GoodsReceipt (that service's created event, goods_receipt.posted), in the
// receipt's transaction. A receipt against an order also publishes the
// order's status move (purchase_order.received once nothing is left open).
func (r *receiver) publishReceiptPosted(
	ctx context.Context,
	head receiptHead,
	total float64,
	orderStatus, newOrderStatus string,
	warnings []string,
) error {
	receipt, err := r.storedRow(ctx, "GoodsReceipt", head.ID, map[string]any{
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
	})
	if err != nil {
		return err
	}
	if len(warnings) > 0 {
		receipt["warnings"] = warnings
	}
	if err := crud.PublishCreated(ctx, "GoodsReceipt", head.ID, receipt); err != nil {
		return err
	}
	return r.publishOrderStatus(ctx, head.PurchaseOrderID, orderStatus, newOrderStatus, map[string]any{
		"order_number": head.PurchaseOrderNumber, "supplier_id": head.SupplierID, "supplier_name": head.SupplierName,
		"goods_receipt_id": head.ID,
	})
}

// publishOrderStatus publishes the status that goods received or sent back
// gave their order, with the order as it is now.
func (r *receiver) publishOrderStatus(ctx context.Context, orderID, was, now string, about map[string]any) error {
	if orderID == "" || was == now {
		return nil
	}
	order, err := r.storedRow(ctx, "PurchaseOrder", orderID, about)
	if err != nil {
		return err
	}
	before := maps.Clone(order)
	before["status"], order["status"] = was, now
	return crud.PublishStatusChange(ctx, "PurchaseOrder", orderID, before, order)
}

// recordReturn writes goods sent back on their receipt and publishes the
// receipt's change, with the return as its supplier_return.
func (r *receiver) recordReturn(ctx context.Context, scope receiptScope, receiptID string, lines []receiptLine, ret supplierReturn) error {
	before, err := r.storedRow(ctx, "GoodsReceipt", receiptID, map[string]any{"id": receiptID})
	if err != nil {
		return err
	}
	if err := r.receipts.RecordReturn(ctx, scope, receiptID, lines, ret); err != nil {
		return err
	}
	sentBack, err := conv.ToSingleMap(ret)
	if err != nil {
		return err
	}
	after, err := r.storedRow(ctx, "GoodsReceipt", receiptID, map[string]any{"supplier_return": sentBack})
	if err != nil {
		return err
	}
	return crud.PublishUpdated(ctx, "GoodsReceipt", receiptID, before, after)
}

// storedRow is a record as it is stored now, with what about adds to it.
func (r *receiver) storedRow(ctx context.Context, entity, id string, about map[string]any) (map[string]any, error) {
	out := maps.Clone(about)
	if r.crud == nil {
		return out, nil
	}
	row, err := r.crud.Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	maps.Copy(out, row)
	return out, nil
}
