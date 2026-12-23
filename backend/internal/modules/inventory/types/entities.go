package types

import (
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Warehouse struct {
	store.BaseModel
	Code          string   `json:"code"           db:"code"`
	Name          string   `json:"name"           db:"name"`
	WarehouseType string   `json:"warehouse_type" db:"warehouse_type"`
	Address       string   `json:"address"        db:"address"`
	City          string   `json:"city"           db:"city"`
	PostalCode    string   `json:"postal_code"    db:"postal_code"`
	Phone         string   `json:"phone"          db:"phone"`
	Email         string   `json:"email"          db:"email"`
	ManagerID     string   `json:"manager_id"     db:"manager_id"`
	Tags          []string `json:"tags"           db:"tags"`
	State         string   `json:"state"          db:"state"`
	Country       string   `json:"country"        db:"country"`
	IsActive      bool     `json:"is_active"      db:"is_active"`
	Archived      bool     `json:"archived"       db:"archived"`
}

// StockAlert summarizes a product that is out of stock, below reorder point, or below safety stock.
type StockAlert struct {
	ProductID         string  `json:"product_id"`
	ProductName       string  `json:"product_name"`
	SKU               string  `json:"sku"`
	QuantityOnHand    float64 `json:"quantity_on_hand"`
	QuantityAvailable float64 `json:"quantity_available"`
	ReorderPoint      float64 `json:"reorder_point"`
	SafetyStock       float64 `json:"safety_stock"`
	AlertType         string  `json:"alert_type"`
	Severity          string  `json:"severity"`
	Deficit           float64 `json:"deficit,omitempty"`
}

// StockKey names one stock_levels row: a product, or one of its variants, in
// a warehouse.
type StockKey struct {
	ProductID   string
	VariantID   string
	WarehouseID string
}

// StockLevel is the stock of a product in a warehouse: of one of its variants
// when VariantID is set (a product with variants holds stock only per variant).
type StockLevel struct {
	store.BaseModel
	ProductID         string  `json:"product_id"         db:"product_id"`
	VariantID         string  `json:"product_variant_id,omitempty" db:"product_variant_id"`
	WarehouseID       string  `json:"warehouse_id"       db:"warehouse_id"`
	QuantityOnHand    float64 `json:"quantity_on_hand"   db:"quantity_on_hand"`
	QuantityReserved  float64 `json:"quantity_reserved"  db:"quantity_reserved"`
	QuantityAvailable float64 `json:"quantity_available" db:"quantity_available"`
	BinLocation       string  `json:"bin_location"       db:"bin_location"`
	UOM               string  `json:"uom"                db:"-"` // may live in raw_payload when no typed column exists
}

// Key is the product, variant and warehouse the row holds stock for.
func (l StockLevel) Key() StockKey {
	return StockKey{ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: l.WarehouseID}
}

// StockReservation records a persisted hold against available stock so that a
// reservation can be confirmed or released later (e.g. an offline POS reconnecting).
// Status is one of: active, released, expired, consumed.
type StockReservation struct {
	store.BaseModel
	ProductID   string     `json:"product_id"             db:"product_id"`
	VariantID   string     `json:"product_variant_id,omitempty" db:"product_variant_id"`
	WarehouseID string     `json:"warehouse_id"           db:"warehouse_id"`
	Quantity    float64    `json:"quantity"               db:"quantity"`
	Status      string     `json:"status"                 db:"status"`
	Reason      string     `json:"reason"                 db:"reason"`
	ReferenceID string     `json:"reference_id,omitempty" db:"reference_id"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"   db:"expires_at"`
	ReleasedAt  *time.Time `json:"released_at,omitempty"  db:"released_at"`
}

type StockMovement struct {
	store.BaseModel
	ProductID       string    `json:"product_id"        db:"product_id"`
	WarehouseID     string    `json:"warehouse_id"      db:"warehouse_id"`
	FromWarehouseID string    `json:"from_warehouse_id" db:"from_warehouse_id"`
	ToWarehouseID   string    `json:"to_warehouse_id"   db:"to_warehouse_id"`
	MovementType    string    `json:"movement_type"     db:"movement_type"`
	ReferenceType   string    `json:"reference_type"    db:"reference_type"`
	ReferenceID     string    `json:"reference_id"      db:"reference_id"`
	ReferenceNumber string    `json:"reference_number"  db:"reference_number"`
	ProductName     string    `json:"product_name"      db:"product_name"`
	WarehouseName   string    `json:"warehouse_name"    db:"warehouse_name"`
	Quantity        float64   `json:"quantity"          db:"quantity"`
	UnitCost        float64   `json:"unit_cost"         db:"unit_cost"`
	TotalValue      float64   `json:"total_value"       db:"total_value"`
	Reason          string    `json:"reason"            db:"reason"`
	Notes           string    `json:"notes"             db:"notes"`
	VariantID       string    `json:"variant_id"        db:"product_variant_id"`
	UnitPrice       float64   `json:"unit_price"        db:"-"` // optional / raw_payload enrichment
	MovedAt         time.Time `json:"moved_at"          db:"moved_at"`
	// HappenedAt is kept in raw_payload when the goods moved before MovedAt.
	HappenedAt time.Time `json:"-" db:"-"`
	// SerialNumber lists the serials the movement carried, joined by ", ".
	SerialNumber string `json:"serial_number" db:"serial_number"`
	// BatchID is the batch the movement carried, when it was one; the units of
	// every batch are in stock_movement_batches.
	BatchID string `json:"batch_id" db:"batch_id"`
}

type StockAdjustment struct {
	store.BaseModel
	AdjustmentNumber string   `json:"adjustment_number"  db:"adjustment_number"`
	WarehouseID      string   `json:"warehouse_id"       db:"warehouse_id"`
	ProductID        string   `json:"product_id"         db:"product_id"`
	ProductVariantID string   `json:"product_variant_id" db:"product_variant_id"`
	AdjustmentType   string   `json:"adjustment_type"    db:"adjustment_type"`
	Quantity         float64  `json:"quantity"           db:"quantity"`
	Reason           string   `json:"reason"             db:"reason"`
	Notes            string   `json:"notes"              db:"notes"`
	PerformedBy      string   `json:"performed_by"       db:"performed_by"`
	ApprovedBy       string   `json:"approved_by"        db:"approved_by"`
	Tags             []string `json:"tags"               db:"tags"`
	SourceType       string   `json:"source_type"        db:"source_type"`
	SourceID         string   `json:"source_id"          db:"source_id"`
}

type GoodsReceipt struct {
	store.BaseModel
	GRNNumber          string          `json:"grn_number"             db:"grn_number"`
	PurchaseOrderID    string          `json:"purchase_order_id"      db:"purchase_order_id"`
	PONumber           string          `json:"po_number"              db:"po_number"`
	SupplierID         string          `json:"supplier_id"            db:"supplier_id"`
	SupplierName       string          `json:"supplier_name"          db:"supplier_name"`
	WarehouseID        string          `json:"warehouse_id"           db:"warehouse_id"`
	WarehouseName      string          `json:"warehouse_name"         db:"warehouse_name"`
	Items              json.RawMessage `json:"items"                  db:"items"`
	Status             string          `json:"status"                 db:"status"`
	InvoiceNumber      string          `json:"invoice_number"         db:"invoice_number"`
	InvoiceAmount      float64         `json:"invoice_amount"         db:"invoice_amount"`
	DiscrepancyNoted   bool            `json:"discrepancy_noted"      db:"discrepancy_noted"`
	DiscrepancyDetails string          `json:"discrepancy_details"    db:"discrepancy_details"`
	QualityCheckPassed bool            `json:"quality_check_passed"   db:"quality_check_passed"`
	Notes              string          `json:"notes"                  db:"notes"`
	Tags               []string        `json:"tags"                   db:"tags"`
	VoidedAt           *time.Time      `json:"voided_at,omitempty"    db:"voided_at"`
	VoidedByID         string          `json:"voided_by_id,omitempty" db:"voided_by_id"`
	VoidReason         string          `json:"void_reason,omitempty"  db:"void_reason"`
}

type SerialNumber struct {
	store.BaseModel
	ProductID string `json:"product_id" db:"product_id"`
	VariantID string `json:"variant_id" db:"variant_id"`
	SerialNo  string `json:"serial_no"  db:"serial_no"`
	Status    string `json:"status"     db:"status"`
}
