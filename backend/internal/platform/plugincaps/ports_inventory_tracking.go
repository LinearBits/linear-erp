package plugincaps

import "context"

const CapInventoryTracking = "inventory.tracking"

// TrackingKey is a product (and optional variant) whose serial/batch flags
// a goods receipt needs.
type TrackingKey struct {
	ProductID string
	VariantID string
}

// InventoryTrackingLine is one receipt line whose serials and batch to record.
type InventoryTrackingLine struct {
	ProductID, VariantID, WarehouseID string
	Quantity                          float64
	SerialNumbers                     []string
	BatchNumber, ExpiryDate           string
}

// InventoryTrackingHead names the goods receipt tracking rows belong to.
type InventoryTrackingHead struct {
	ID, Number, PurchaseOrderID, WarehouseID string
}

// InventoryTrackingPort loads product tracking flags and records serials/batches.
type InventoryTrackingPort interface {
	ProductTracking(ctx context.Context, tenantID, companyID string, keys []TrackingKey) (map[TrackingKey]TrackingFlags, error)
	ExistingSerials(ctx context.Context, tenantID, companyID string, serials []string) ([]string, error)
	RecordTracking(ctx context.Context, tenantID, companyID, userID string, head InventoryTrackingHead, lines []InventoryTrackingLine) error
}
