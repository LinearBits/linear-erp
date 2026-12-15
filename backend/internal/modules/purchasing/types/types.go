package types

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

const (
	EntityPurchaseOrder     = "PurchaseOrder"
	EntityPurchaseOrderItem = "PurchaseOrderItem"
	EntityRFQ               = "RFQ"
	EntityVendorQuotation   = "VendorQuotation"
)

// PurchaseOrderMetricsSnapshot is a scoped SQL aggregate for PO list KPIs.
type PurchaseOrderMetricsSnapshot struct {
	TotalCount        int64              `json:"total_count"`
	ApprovedCount     int64              `json:"approved_count"`
	PendingCount      int64              `json:"pending_count"`
	TotalAmount       float64            `json:"total_amount"`
	AmountsByCurrency map[string]float64 `json:"amounts_by_currency"`
}

type Repository interface {
	AggregatePurchaseOrderMetrics(ctx context.Context, tenantID, companyID string) (*PurchaseOrderMetricsSnapshot, error)
}

type Service interface {
	crud.Service
	PurchaseOrderItems() crud.Service
}
