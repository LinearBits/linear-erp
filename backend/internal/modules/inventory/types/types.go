package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type BaseModel = store.BaseModel

var NewBaseModel = store.NewBaseModel

type ListResult[T any] = store.ListResult[T]

// StockUpdateItem is one line of an in-process AtomicStockUpdate batch.
type StockUpdateItem struct {
	ProductID   string
	WarehouseID string
	VariantID   string
	// QuantityChange is signed: positive adds stock, negative removes it.
	QuantityChange float64
	MovementType   string
	Reason         string
	ReferenceType  string
	ReferenceID    string
	// ReferenceNumber is the number of the line's document, when it differs
	// from the request's.
	ReferenceNumber string
	// UnitCost is the acquisition cost of an inbound receipt line; it blends
	// into the moving average. Other lines move at the average.
	UnitCost float64
	// UnitCostProvided distinguishes an explicit zero cost from an omitted cost.
	UnitCostProvided bool
	// ReservationRef names the reservation reference (a POS session) whose
	// holds on this line a decrement consumes.
	ReservationRef string
	// SerialNumbers are the units a serial-tracked line moves; the movement
	// records them, so a serial's history lists it.
	SerialNumbers []string
	// Batches are the units of each batch a batch-tracked line moves; they add
	// up to its quantity, and move with it (see plugincaps.StockItem).
	Batches []plugincaps.StockBatch
}

// AtomicStockUpdateRequest is an in-process, transactional multi-line stock
// mutation. The request-level fields are defaults for its lines.
type AtomicStockUpdateRequest struct {
	Items                    []StockUpdateItem
	TenantID                 string
	CompanyID                string
	MeasureValuation         bool
	RequireEmptyStockHistory bool      `json:"-"`
	OpeningBatchNumber       string    `json:"-"`
	MovedAt                  time.Time `json:"-"`
	// HappenedAt: see plugincaps.StockUpdateRequest.
	HappenedAt time.Time `json:"-"`
	// SerialsLocked says the transaction has locked every serial the lines name.
	SerialsLocked bool `json:"-"`
	MovementType  string
	Reason        string
	ReferenceType string
	ReferenceID   string
	// ReferenceNumber is the document's number (ADJ-0001, an invoice number):
	// the movements store it so the movement list can be searched by it.
	ReferenceNumber string
}

// AdjustStockRequest creates a stock adjustment record.
type AdjustStockRequest struct {
	ID               string   `json:"id"`
	AdjustmentNumber string   `json:"adjustment_number,omitempty"`
	ProductID        string   `json:"product_id"`
	WarehouseID      string   `json:"warehouse_id"`
	AdjustmentType   string   `json:"adjustment_type"`
	UnitCost         *float64 `json:"unit_cost,omitempty"`
	Quantity         float64  `json:"quantity"`
	Reason           string   `json:"reason"`
	TenantID         string   `json:"tenant_id"`
	CompanyID        string   `json:"company_id"`
	VariantID        string   `json:"variant_id,omitempty"`
	// SerialNumbers name the units of a serial-tracked product (one per unit):
	// written off on a decrease, registered on an increase.
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	// BatchNumber is the batch of a batch-tracked product the quantity moves
	// in or out of; ExpiryDate is used when an increase registers it.
	BatchNumber string `json:"batch_number,omitempty"`
	ExpiryDate  string `json:"expiry_date,omitempty"`
	// SourceType and SourceID name the document whose returned goods the
	// adjustment takes out. Only the server sets them.
	SourceType string `json:"-"`
	SourceID   string `json:"-"`
}

// StockTransferActionRequest names the transfer a lifecycle action
// (shipStockTransfer, receiveStockTransfer, cancelStockTransfer) moves.
type StockTransferActionRequest struct {
	TransferID string `json:"transfer_id"`
	// Items are the received quantities per transfer line (receive only); a
	// line not listed is received in full.
	Items []StockTransferReceiptLine `json:"items,omitempty"`
}

// StockTransferReceiptLine is the quantity of one transfer line that arrived.
// A serial-tracked line received short names the serials that arrived; the
// others are written off with the shortfall.
type StockTransferReceiptLine struct {
	ItemID           string   `json:"item_id"`
	ReceivedQuantity float64  `json:"received_quantity"`
	SerialNumbers    []string `json:"serial_numbers,omitempty"`
}

type StockTransferActionResponse struct {
	TransferID string `json:"transfer_id"`
	Status     string `json:"status"`
}

// ReserveStockRequest reserves available stock for a pending order: the
// variant's stock for a product with variants. A POS cart hold is named by
// its session and cart tab (plugincaps.POSHoldReference) instead of a
// reservation_id; RegisterID picks its warehouse and ExpiresInMinutes its
// lifetime.
type ReserveStockRequest struct {
	ProductID        string  `json:"product_id"`
	VariantID        string  `json:"variant_id,omitempty"`
	WarehouseID      string  `json:"warehouse_id"`
	Quantity         float64 `json:"quantity"`
	ReservationID    string  `json:"reservation_id"`
	Reason           string  `json:"reason"`
	RegisterID       string  `json:"register_id,omitempty"`
	SessionID        string  `json:"session_id,omitempty"`
	CartTabID        string  `json:"cart_tab_id,omitempty"`
	ExpiresInMinutes int     `json:"expires_in_minutes,omitempty"`
	// NoExpiry keeps the hold until it is released or consumed: a draft stock
	// transfer holds its stock until it ships or is cancelled. A client
	// cannot set it.
	NoExpiry bool `json:"-"`
}

// Normalize names a POS hold by its session and cart tab when the request
// carries no reservation_id.
func (r *ReserveStockRequest) Normalize() {
	if r.ReservationID == "" && r.SessionID != "" {
		r.ReservationID = plugincaps.POSHoldReference(r.SessionID, r.CartTabID)
	}
}

// GetInventoryHubStatsRequest defines parameters for fetching inventory metrics.
type GetInventoryHubStatsRequest struct {
	WarehouseID string `json:"warehouse_id"`
	TenantID    string `json:"tenant_id"`
	CompanyID   string `json:"company_id"`
}

// GetInventoryHubStatsResponse provides a high-level summary of inventory health.
type GetInventoryHubStatsResponse struct {
	TotalProducts     int64   `json:"total_products"`
	LowStockCount     int64   `json:"low_stock_count"`
	OutOfStockCount   int64   `json:"out_of_stock_count"`
	TotalValue        float64 `json:"total_value"`
	ValuationCurrency string  `json:"valuation_currency"`
	// ValuationIncomplete is true when TotalValue could not be computed (BE-004).
	// Clients should treat TotalValue as unavailable rather than a real zero.
	ValuationIncomplete bool `json:"valuation_incomplete,omitempty"`
	// StatsIncomplete is true when product/low/out counts could not be aggregated
	// (e.g. read pool unavailable). Clients should not treat zero counts as authoritative.
	StatsIncomplete bool `json:"stats_incomplete,omitempty"`
}

// SaveWarehouseLevelsRequest sets what warehouses want of one item: a
// variant, or a product (which counts for its variants without levels of
// their own).
type SaveWarehouseLevelsRequest struct {
	ProductID string           `json:"product_id"`
	VariantID string           `json:"product_variant_id,omitempty"`
	Levels    []WarehouseLevel `json:"levels"`
}

// WarehouseLevel is what one warehouse wants of an item: the level it is
// reordered at there, the most it holds, and its bin.
type WarehouseLevel struct {
	WarehouseID   string   `json:"warehouse_id"`
	ReorderLevel  *float64 `json:"reorder_level,omitempty"`
	MaxStockLevel *float64 `json:"max_stock_level,omitempty"`
	BinLocation   string   `json:"bin_location,omitempty"`
}

type SaveWarehouseLevelsResponse struct {
	Saved int `json:"saved"`
}

// GetLowStockItemsRequest asks for the company's low-stock sellable items.
type GetLowStockItemsRequest struct {
	// Limit caps the items returned (default 10, at most 500); Count is always the full count.
	Limit int `json:"limit"`
	// ByProduct returns one row per product (its lowest item), so a list of
	// products is not cut short by one product's many variants.
	ByProduct bool `json:"by_product"`
	// ProductIDs, when set, lists only the low items of these products (a
	// purchase order drafted for the products a buyer picked).
	ProductIDs []string `json:"product_ids,omitempty"`
}

// LowStockItem is a sellable item (a variant, or a product without variants)
// at or below its reorder threshold.
type LowStockItem struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	Name        string  `json:"name"`
	VariantName string  `json:"variant_name,omitempty"`
	SKU         string  `json:"sku"`
	OnHand      float64 `json:"on_hand"`
	Threshold   float64 `json:"threshold"`
	// WarehouseID is the warehouse OnHand and Threshold are of, when it is
	// low by its own level while the company as a whole is not.
	WarehouseID   string `json:"warehouse_id,omitempty"`
	WarehouseName string `json:"warehouse_name,omitempty"`
	// SuggestedQuantity and Priority are what the company's own reorder rule
	// says to order; left out without one.
	SuggestedQuantity float64 `json:"suggested_quantity,omitempty"`
	Priority          string  `json:"priority,omitempty"`
	// LowItems is, on a ByProduct row, how many of the product's items are low.
	LowItems int64 `json:"low_items,omitempty"`
}

// GetLowStockItemsResponse is the low-stock counts and the first rows.
type GetLowStockItemsResponse struct {
	// Count is the number of rows the request lists: ProductCount with
	// ByProduct, else ItemCount.
	Count int64 `json:"count"`
	// ProductCount is the products with at least one low item: the low-stock
	// figure every screen shows.
	ProductCount int64 `json:"product_count"`
	// ItemCount is the low items (variants, and products without variants).
	ItemCount int64          `json:"item_count"`
	Items     []LowStockItem `json:"items"`
}

// StockLevelResponse represents the current stock state of a product.
type StockLevelResponse struct {
	ProductID         string  `json:"product_id"`
	VariantID         string  `json:"variant_id,omitempty"`
	WarehouseID       string  `json:"warehouse_id"`
	QuantityOnHand    float64 `json:"quantity_on_hand"`
	QuantityAvailable float64 `json:"quantity_available"`
	QuantityReserved  float64 `json:"quantity_reserved"`
	UOM               string  `json:"uom,omitempty"`
	// ReorderPoint and SafetyStock are populated when product threshold data is available.
	ReorderPoint float64 `json:"reorder_point,omitempty"`
	SafetyStock  float64 `json:"safety_stock,omitempty"`
}

type AdjustStockResponse struct {
	ID      string `json:"id"`
	Number  string `json:"adjustment_number,omitempty"`
	Success bool   `json:"success"`
	// Status is posted, or pending_approval for an adjustment above the
	// user's limit that waits for its approval request.
	Status     string `json:"status"`
	ApprovedBy string `json:"approved_by,omitempty"`
	// ApprovalNote is why the company's own rule wants it approved.
	ApprovalNote string `json:"approval_note,omitempty"`
}

type AtomicStockUpdateResponse struct {
	Success          bool                            `json:"success"`
	UpdatedItems     []AtomicStockUpdateItemResponse `json:"updated_items"`
	ValuationChanges map[string]float64              `json:"valuation_changes,omitempty"`
}

type AtomicStockUpdateItemResponse struct {
	ProductID      string  `json:"product_id"`
	VariantID      string  `json:"variant_id,omitempty"`
	WarehouseID    string  `json:"warehouse_id"`
	QuantityChange float64 `json:"quantity_change"`
	NewQuantity    float64 `json:"new_quantity"`
	NewAvailable   float64 `json:"new_available"`
	// UnitCost is the cost the line moved at, read under the product's cost
	// lock (the recorded movement's unit cost): journals of the move use it.
	UnitCost float64 `json:"unit_cost,omitempty"`
}

type ReserveStockResponse struct {
	Success bool `json:"success"`
	// ReservationID is the hold's id; release or delete the hold by it.
	ReservationID string     `json:"reservation_id"`
	ReferenceID   string     `json:"reference_id,omitempty"`
	WarehouseID   string     `json:"warehouse_id,omitempty"`
	Quantity      float64    `json:"quantity,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
}

// CreateStockTransferRequest records a draft transfer with its lines in one
// transaction. ReceiveNow ships and receives it at once (a quick transfer).
type CreateStockTransferRequest struct {
	// ID is the client's id for the transfer (a UUID), kept across retries:
	// a retry of a transfer already recorded returns it instead of a second.
	ID              string                    `json:"id,omitempty"`
	FromWarehouseID string                    `json:"from_warehouse_id"`
	ToWarehouseID   string                    `json:"to_warehouse_id"`
	TransferDate    string                    `json:"transfer_date,omitempty"`
	Reason          string                    `json:"reason,omitempty"`
	Notes           string                    `json:"notes,omitempty"`
	Items           []CreateStockTransferLine `json:"items"`
	ReceiveNow      bool                      `json:"receive_now,omitempty"`
}

// CreateStockTransferLine is one line of a transfer. A serial-tracked product
// names one serial per unit (available in the source warehouse); a
// batch-tracked product names its batch.
type CreateStockTransferLine struct {
	ProductID     string   `json:"product_id"`
	VariantID     string   `json:"variant_id,omitempty"`
	ProductName   string   `json:"product_name,omitempty"`
	Quantity      float64  `json:"quantity"`
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	BatchNumber   string   `json:"batch_number,omitempty"`
}

// AllocateLandedCostsRequest spreads freight, duty and other costs of a goods
// receipt over its lines and capitalises them into the products' cost.
type AllocateLandedCostsRequest struct {
	// ID is the client's id for the landed cost (a UUID), kept across retries:
	// a retry of one already recorded returns it instead of a second. A receipt
	// takes a further landed cost only under an id of its own.
	ID               string           `json:"id,omitempty"`
	GoodsReceiptID   string           `json:"goods_receipt_id"`
	AllocationMethod string           `json:"allocation_method,omitempty"` // by_value (default), by_quantity, by_weight, by_volume
	Costs            []LandedCostLine `json:"costs"`
	// BillReference is the number of the carrier's or customs bill.
	BillReference string `json:"bill_reference,omitempty"`
}

type LandedCostLine struct {
	CostType    string  `json:"cost_type,omitempty"` // freight, duty, insurance, handling, other
	Description string  `json:"description,omitempty"`
	Amount      float64 `json:"amount"`
}

type AllocateLandedCostsResponse struct {
	ID          string                 `json:"id"`
	TotalCost   float64                `json:"total_cost"`
	Method      string                 `json:"method"`
	Allocations []LandedCostAllocation `json:"allocations"`
}

type LandedCostAllocation struct {
	ProductID         string  `json:"product_id"`
	VariantID         string  `json:"variant_id,omitempty"`
	OriginalCost      float64 `json:"original_cost"`
	AllocatedCost     float64 `json:"allocated_cost"`
	PerUnitLandedCost float64 `json:"per_unit_landed_cost"`
	AllocationRatio   float64 `json:"allocation_ratio"`
	Capitalized       bool    `json:"capitalized"`
}

// ReverseLandedCostRequest takes an allocated landed cost back out of the books.
type ReverseLandedCostRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type ReverseLandedCostResponse struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	TotalCost float64 `json:"total_cost"`
	// FromStock left the value of the stock still on hand; FromCostOfSales is
	// the rest, of goods already sold.
	FromStock       float64 `json:"from_stock"`
	FromCostOfSales float64 `json:"from_cost_of_sales"`
}

// ListRefusedStockPostingsRequest lists the company's open refused stock postings.
type ListRefusedStockPostingsRequest struct{}

// RefusedStockPostingRequest names one refused stock posting.
type RefusedStockPostingRequest struct {
	ID string `json:"id"`
	// WarehouseID is where a retry takes the goods from, or puts them back,
	// when the document names no warehouse.
	WarehouseID string `json:"warehouse_id,omitempty"`
	// Lines are the units a retry moves, in place of what the document names.
	Lines []RefusedStockLineUnits `json:"lines,omitempty"`
}

// RefusedStockLineUnits names the units of one line of the document, counted
// from 0.
type RefusedStockLineUnits struct {
	Line          int                     `json:"line"`
	SerialNumbers []string                `json:"serial_numbers,omitempty"`
	Batches       []plugincaps.StockBatch `json:"batches,omitempty"`
}
