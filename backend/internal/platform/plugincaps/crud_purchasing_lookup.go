package plugincaps

import (
	"context"
	"fmt"
	"strconv"
)

// CRUDPurchasingLookup adapts platform.crud for purchasing-domain reads without
// importing feature modules.
type CRUDPurchasingLookup struct {
	crud CRUDPort
}

// NewCRUDPurchasingLookup returns a PurchasingLookupPort backed by CRUDPort.
func NewCRUDPurchasingLookup(crud CRUDPort) PurchasingLookupPort {
	return &CRUDPurchasingLookup{crud: crud}
}

func (p *CRUDPurchasingLookup) GetPurchaseOrder(ctx context.Context, purchaseOrderID string) (*PurchaseOrderMatchInfo, error) {
	row, err := p.GetPurchaseOrderRecord(ctx, purchaseOrderID)
	if err != nil {
		return nil, err
	}
	total := crudToFloat64(row["total"])
	if total == 0 {
		total = crudToFloat64(row["total_amount"])
	}
	return &PurchaseOrderMatchInfo{
		PurchaseOrderID: purchaseOrderID,
		Total:           total,
		SupplierID:      crudStringify(row["supplier_id"]),
	}, nil
}

func (p *CRUDPurchasingLookup) GetPurchaseOrderRecord(ctx context.Context, purchaseOrderID string) (map[string]any, error) {
	return crudGetRecord(ctx, p.crud, "PurchaseOrder", purchaseOrderID, "purchase_order_id is required", "plugincaps.purchasing.get_po_failed", "plugincaps.CRUDPurchasingLookup.GetPurchaseOrderRecord")
}

func (p *CRUDPurchasingLookup) ListPurchaseOrders(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, "PurchaseOrder", "plugincaps.purchasing.list_po_failed", "plugincaps.CRUDPurchasingLookup.ListPurchaseOrders", filters, limit, offset)
}

func (p *CRUDPurchasingLookup) GetGoodsReceipt(ctx context.Context, receiptID string) (*GoodsReceiptMatchInfo, error) {
	row, err := p.GetGoodsReceiptRecord(ctx, receiptID)
	if err != nil {
		return nil, err
	}
	return &GoodsReceiptMatchInfo{
		ReceiptID:     receiptID,
		InvoiceAmount: crudToFloat64(row["invoice_amount"]),
	}, nil
}

func (p *CRUDPurchasingLookup) GetGoodsReceiptRecord(ctx context.Context, receiptID string) (map[string]any, error) {
	return crudGetRecord(ctx, p.crud, "GoodsReceipt", receiptID, "receipt_id is required", "plugincaps.purchasing.get_receipt_failed", "plugincaps.CRUDPurchasingLookup.GetGoodsReceiptRecord")
}

func crudStringify(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprint(v)
	}
}

func crudToFloat64(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	default:
		return 0
	}
}

var _ PurchasingLookupPort = (*CRUDPurchasingLookup)(nil)
