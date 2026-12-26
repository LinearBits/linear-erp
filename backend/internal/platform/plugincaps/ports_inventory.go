package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// inventory.stock
// ---------------------------------------------------------------------------

// StockItem is a single stock mutation line.
type StockItem struct {
	ProductID   string
	WarehouseID string
	VariantID   string
	// Delta is the signed quantity change: positive adds stock, negative
	// removes it.
	Delta        float64
	MovementType string // e.g. "sale"
	ReferenceID  string // originating document id (e.g. sale id)
	// ReferenceNumber is the document's number (a sale, return or receipt
	// number): the movement stores it so the movement list can be searched by it.
	ReferenceNumber string
	// UnitCost is the per-unit acquisition cost of an inbound line (purchase or
	// goods receipt, production output). It feeds weighted-average cost and the
	// movement's cost layer; zero means "no cost information".
	UnitCost float64
	// UnitCostProvided says UnitCost is the line's real cost even when it is
	// zero: a void or return puts stock back at the cost it left at, and a
	// line that left at zero must not come back at the current average.
	UnitCostProvided bool
	// ReservationRef makes a decrement consume the active stock holds that
	// reference (a POS session) placed on the line, so a sale is not blocked
	// by the stock its own cart reserved.
	ReservationRef string
	// SerialNumbers are the units a serial-tracked line moves. The movement
	// records them, so a serial's history lists the sale, return or receipt.
	SerialNumbers []string
	// Batches are the units of each batch a batch-tracked line moves; they add
	// up to its quantity. Inventory moves the batches with the line: a caller
	// only names them.
	Batches []StockBatch
}

// StockBatch is how many units of one batch a stock line moves, always
// positive: the line's Delta says which way.
type StockBatch struct {
	BatchNumber string  `json:"batch_number"`
	Quantity    float64 `json:"quantity"`
	// ExpiryDate (YYYY-MM-DD) is the day the batch expires, for goods coming
	// in: it is kept on a batch that has none.
	ExpiryDate string `json:"expiry_date,omitempty"`
}

// StockUpdateRequest is a transactional, multi-line stock mutation.
type StockUpdateRequest struct {
	TenantID         string
	CompanyID        string
	Items            []StockItem
	MeasureValuation bool
	MovedAt          time.Time
	// HappenedAt is when the goods changed hands, where that was before the
	// books heard of it: a sale made without a connection. A stock count goes
	// by it; everything else by MovedAt.
	HappenedAt time.Time
}

type StockUpdateResult struct {
	ValuationChanges map[string]float64
}

// InventoryPort is the stock-mutation capability the POS plugin requires. The
// concrete implementation is provided by the inventory plugin. Errors propagate
// unchanged so callers can still detect domain conditions such as insufficient
// stock via the platform error code.
type InventoryPort interface {
	// AtomicStockUpdate runs in the caller's transaction. A caller whose lines
	// name serial numbers updates or locks those rows first, all at once in
	// order of row id, so two documents never wait for each other.
	AtomicStockUpdate(ctx context.Context, req StockUpdateRequest) (StockUpdateResult, error)
}

// OpeningStockRequest is the stock a product starts with in one warehouse.
type OpeningStockRequest struct {
	TenantID    string
	CompanyID   string
	ProductID   string
	WarehouseID string
	Quantity    float64
	// UnitCost is nil when the cost is unknown: the product's own cost is used.
	UnitCost *float64
	Reason   string
}

// OpeningStockResult reports how the opening stock was recorded.
type OpeningStockResult struct {
	// PendingApproval is true when the quantity is above the caller's limit:
	// no stock moves until it is approved.
	PendingApproval bool
}

// OpeningStockPort books opening stock as a stock adjustment against opening
// balance equity, so the stock and the ledger start equal. The inventory.stock
// provider implements it beside InventoryPort.
type OpeningStockPort interface {
	PostOpeningStock(ctx context.Context, req OpeningStockRequest) (OpeningStockResult, error)
}

// SaleStockPort says whether a sale's stock lines would be refused for taking
// an item below zero, moving nothing: the till asks before it takes the money.
// Stock held by another cart, and stock sold in between, is left to the sale
// itself. The inventory.stock provider implements it beside InventoryPort.
type SaleStockPort interface {
	CheckSaleStock(ctx context.Context, req StockUpdateRequest) error
}

// BatchPickPort says which batches lines leaving stock would come from when
// nobody chooses them: earliest expiry first, for the parts of a bundle. A
// line that names its batches keeps them, and what it takes is not offered to
// another. The answer is per line, nil for goods not tracked by batch; it
// moves nothing. The inventory.stock provider implements it beside
// InventoryPort.
type BatchPickPort interface {
	PickBatches(ctx context.Context, req StockUpdateRequest) ([][]StockBatch, error)
}

// UnitPick is where a document line ships from and which units of a tracked
// product it ships. It reads as the line's own fields do.
type UnitPick struct {
	WarehouseID   string       `json:"warehouse_id,omitempty"`
	SerialNumbers []string     `json:"serial_numbers,omitempty"`
	Batches       []StockBatch `json:"batches,omitempty"`
}

// UnitPickRequest asks which units Quantity of a product would ship.
type UnitPickRequest struct {
	ProductID string
	VariantID string
	Quantity  float64
	// Named is what the caller already chose. It is kept, and only what is
	// missing is chosen: the warehouse is the company's default for invoices.
	Named UnitPick
}

// UnitPickPort chooses the units of a document that bills a product nobody
// picks by hand, such as a completed booking or a ticket sold at the box
// office: serial numbers longest in stock, locked for the caller's
// transaction so no other document takes them, or batches earliest expiry
// first. The answer is empty for a product that keeps no stock or is not
// tracked. Too little in stock is an error that names the product. It moves
// nothing: put the answer on the line and let the document ship it. The
// inventory.stock provider implements it beside InventoryPort.
type UnitPickPort interface {
	PickUnits(ctx context.Context, req UnitPickRequest) (UnitPick, error)
}

// ---------------------------------------------------------------------------
// inventory.lookup
// ---------------------------------------------------------------------------

// StockInfo represents stock levels and availability for a product variant.
type StockInfo struct {
	ProductID    string  `json:"product_id"`
	VariantID    string  `json:"variant_id,omitempty"`
	WarehouseID  string  `json:"warehouse_id"`
	OnHandQty    float64 `json:"on_hand_qty"`
	ReservedQty  float64 `json:"reserved_qty"`
	AvailableQty float64 `json:"available_qty"`
	ReorderPoint float64 `json:"reorder_point"`
	IsLowStock   bool    `json:"is_low_stock"`
}

// InventoryLookupPort is the inventory query capability provided by the inventory module.
// Other modules use this to check stock levels and availability without importing inventory directly.
type InventoryLookupPort interface {
	// GetStockLevel returns current stock levels for a product in a warehouse.
	GetStockLevel(ctx context.Context, productID, warehouseID string) (*StockInfo, error)
	// GetVariantStockLevel returns stock levels for a specific variant.
	GetVariantStockLevel(ctx context.Context, productID, variantID, warehouseID string) (*StockInfo, error)
	// CheckAvailability checks if sufficient stock is available for a purchase.
	CheckAvailability(ctx context.Context, productID string, quantity float64) (bool, error)
	// GetWarehouseStocks returns all stock levels in a warehouse.
	GetWarehouseStocks(ctx context.Context, warehouseID string, limit int) ([]StockInfo, error)
	// ListStockLevels returns scoped stock-level rows for cross-module reads.
	ListStockLevels(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	// ListStockLevelsForUpdate locks and returns stock-level rows inside a transaction.
	ListStockLevelsForUpdate(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	// ListWarehouses returns scoped warehouse rows for cross-module reads.
	ListWarehouses(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	// GetDefaultWarehouseID returns the company's default warehouse: its
	// oldest active one (defaultwarehouse.ID).
	GetDefaultWarehouseID(ctx context.Context) (string, error)
	// ValueInventory values stock with the inventory module's costing engine.
	InventoryValuationPort
}

// InventoryValuationItem is one product's on-hand value under the inventory
// module's costing method.
type InventoryValuationItem struct {
	ProductID string
	Quantity  float64
	Value     float64
}

// InventoryValuation is the inventory module's valuation of a company's stock.
type InventoryValuation struct {
	// Method is the costing method applied (fifo, lifo, weighted_average).
	Method string
	Items  []InventoryValuationItem
	// Truncated is set when the movement history was too large to replay in
	// full, so the per-product values are not reliable.
	Truncated bool
}

// InventoryValuationPort values stock with the inventory module's costing
// engine.
type InventoryValuationPort interface {
	ValueInventory(ctx context.Context, tenantID, companyID string) (*InventoryValuation, error)
}
