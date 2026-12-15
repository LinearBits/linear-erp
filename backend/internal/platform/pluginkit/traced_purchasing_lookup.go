package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedPurchasingLookup forwards purchasing lookups and keeps the existing span names.
type TracedPurchasingLookup struct {
	Resolve func(context.Context) (plugincaps.PurchasingLookupPort, error)
}

func (p TracedPurchasingLookup) GetPurchaseOrder(ctx context.Context, purchaseOrderID string) (*plugincaps.PurchaseOrderMatchInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyPurchasingLookupPort.GetPurchaseOrder")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetPurchaseOrder(ctx, purchaseOrderID)
}

func (p TracedPurchasingLookup) GetGoodsReceipt(ctx context.Context, receiptID string) (*plugincaps.GoodsReceiptMatchInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyPurchasingLookupPort.GetGoodsReceipt")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetGoodsReceipt(ctx, receiptID)
}

func (p TracedPurchasingLookup) GetPurchaseOrderRecord(ctx context.Context, purchaseOrderID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyPurchasingLookupPort.GetPurchaseOrderRecord")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetPurchaseOrderRecord(ctx, purchaseOrderID)
}

func (p TracedPurchasingLookup) ListPurchaseOrders(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyPurchasingLookupPort.ListPurchaseOrders")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, 0, err
	}
	return port.ListPurchaseOrders(ctx, filters, limit, offset)
}

func (p TracedPurchasingLookup) GetGoodsReceiptRecord(ctx context.Context, receiptID string) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyPurchasingLookupPort.GetGoodsReceiptRecord")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetGoodsReceiptRecord(ctx, receiptID)
}

// PurchasingLookupFromRegistry returns a PurchasingLookupPort that resolves CapPurchasingLookup through
// registry on every call.
func PurchasingLookupFromRegistry(registry ServiceRegistry) plugincaps.PurchasingLookupPort {
	return TracedPurchasingLookup{Resolve: NewPort(registry, PurchasingLookupCapability).Resolve}
}
