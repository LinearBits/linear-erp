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
	EntityPurchaseRequest   = "PurchaseRequest"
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
	// OpenOrderQuantities is what open purchase orders, drafts included, still
	// bring of the products, per variant and warehouse.
	OpenOrderQuantities(ctx context.Context, tenantID, companyID string, productIDs []string) (map[OpenOrderKey]float64, error)
	// CompaniesDraftingReorders are the active companies that turned on the
	// daily drafting of purchase orders, across tenants.
	CompaniesDraftingReorders(ctx context.Context) ([]CompanyRef, error)
	// LockReorder holds the company's reorder runs until ctx's transaction ends.
	LockReorder(ctx context.Context, tenantID, companyID string) error
	// OrdersOfReorder are the orders drafted by the reorder run requestID.
	// ran is true even when they were all deleted since.
	OrdersOfReorder(ctx context.Context, tenantID, companyID, requestID string) (orders []DraftedOrder, ran bool, err error)
}

type Service interface {
	crud.Service
	PurchaseOrderItems() crud.Service
}
