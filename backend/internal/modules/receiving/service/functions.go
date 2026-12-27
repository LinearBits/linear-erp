package service

import (
	"context"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Receiver posts goods receipts: against a purchase order, or quick from a
// supplier without one.
type Receiver interface {
	ReceivePurchaseOrder(ctx context.Context, req receivingtypes.ReceivePurchaseOrderRequest) (receivingtypes.ReceivePurchaseOrderResult, error)
	QuickReceive(ctx context.Context, req receivingtypes.QuickReceiveRequest) (receivingtypes.QuickReceiveResult, error)
	ReturnToSupplier(ctx context.Context, req receivingtypes.ReturnToSupplierRequest) (receivingtypes.ReturnToSupplierResult, error)
	BillPurchaseOrder(ctx context.Context, req receivingtypes.BillPurchaseOrderRequest) (receivingtypes.BillPurchaseOrderResult, error)
}

// RegisterFunctions wires the receiving functions into the platform registry.
func RegisterFunctions(registry *functions.Registry, receiver Receiver) {
	functions.RegisterTyped(registry, "receivePurchaseOrder", func(ctx context.Context, req receivingtypes.ReceivePurchaseOrderRequest) (any, error) {
		return receiver.ReceivePurchaseOrder(ctx, req)
	}, functions.WithPermission("purchaseorder", "receive"), functions.WithBranchChoice())
	functions.RegisterTyped(registry, "quickReceive", func(ctx context.Context, req receivingtypes.QuickReceiveRequest) (any, error) {
		return receiver.QuickReceive(ctx, req)
	}, functions.WithPermission("stocklevel", plugincaps.ActionEdit), functions.WithBranchChoice())
	// Sending goods back undoes receiving them: the same permission.
	functions.RegisterTyped(registry, "returnToSupplier", func(ctx context.Context, req receivingtypes.ReturnToSupplierRequest) (any, error) {
		return receiver.ReturnToSupplier(ctx, req)
	}, functions.WithPermission("purchaseorder", "receive"), functions.WithRecord("GoodsReceipt", "receipt_id"))
	// Issuing bills is accounts payable's step, as on the bills list.
	functions.RegisterTyped(registry, "billPurchaseOrder", func(ctx context.Context, req receivingtypes.BillPurchaseOrderRequest) (any, error) {
		return receiver.BillPurchaseOrder(ctx, req)
	}, functions.WithPermission("invoice", plugincaps.ActionEdit), functions.WithRecord("PurchaseOrder", "purchase_order_id"))
}
