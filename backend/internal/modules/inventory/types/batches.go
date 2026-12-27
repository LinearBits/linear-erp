package types

import "time"

// GetSellableTrackingRequest asks what a line of one product (and variant)
// sold from a warehouse can name.
type GetSellableTrackingRequest struct {
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id,omitempty"`
	WarehouseID string `json:"warehouse_id"`
	// Quantity is what the line sells: the batches come with a suggestion of
	// how much to take from each, earliest expiry first.
	Quantity float64 `json:"quantity,omitempty"`
	// Search narrows the serial numbers to those containing it.
	Search string `json:"search,omitempty"`
}

// GetSellableTrackingResponse lists the serial numbers and batches a line can
// be sold with now. A product that tracks neither has none.
type GetSellableTrackingResponse struct {
	TracksSerials bool             `json:"tracks_serials"`
	TracksBatches bool             `json:"tracks_batches"`
	Serials       []SellableSerial `json:"serials"`
	// SerialCount is how many serial numbers match; the list stops at 200.
	SerialCount int64           `json:"serial_count"`
	Batches     []SellableBatch `json:"batches"`
	// BatchShortfall is how much of Quantity the batches cannot cover.
	BatchShortfall float64 `json:"batch_shortfall"`
}

type SellableSerial struct {
	SerialNumber string    `json:"serial_number"`
	ReceivedAt   time.Time `json:"received_at"`
}

// SellableBatch is an active, unexpired batch with units in the warehouse.
type SellableBatch struct {
	BatchID     string `json:"batch_id"`
	BatchNumber string `json:"batch_number"`
	// ExpiryDate is YYYY-MM-DD, empty for a batch that does not expire.
	ExpiryDate string `json:"expiry_date"`
	// Quantity is what the line can take, UnplacedQuantity included: units
	// whose warehouse was never recorded.
	Quantity         float64 `json:"quantity"`
	UnplacedQuantity float64 `json:"unplaced_quantity"`
	// SuggestedQuantity is what to take from this batch for the asked quantity.
	SuggestedQuantity float64 `json:"suggested_quantity"`
}

// ListBatchStockRequest asks where batches are.
type ListBatchStockRequest struct {
	BatchIDs []string `json:"batch_ids"`
}

type ListBatchStockResponse struct {
	Places []BatchPlace `json:"places"`
}

// BatchPlace is the units of a batch in one warehouse, per variant. Without a
// warehouse their place was never recorded.
type BatchPlace struct {
	BatchID       string  `json:"batch_id"`
	WarehouseID   string  `json:"warehouse_id"`
	WarehouseName string  `json:"warehouse_name"`
	VariantID     string  `json:"variant_id"`
	Quantity      float64 `json:"quantity"`
}

// GetBatchTraceRequest names the batch to follow.
type GetBatchTraceRequest struct {
	BatchID string `json:"batch_id"`
}

// GetBatchTraceResponse follows a batch: what it is, where its units are and
// every stock movement that carried it, oldest first.
type GetBatchTraceResponse struct {
	Batch  TracedBatch  `json:"batch"`
	Places []BatchPlace `json:"places"`
	// InTransit is on its way between warehouses. It is left at 0 for a caller
	// held to some branches, who sees only the places and movements of those.
	InTransit float64 `json:"in_transit"`
	// Unrecorded is the units in the warehouses that no movement below brought
	// in: they were there before movements recorded their batches.
	Unrecorded float64         `json:"unrecorded"`
	Movements  []BatchMovement `json:"movements"`
	// More is true when the batch has more movements than are listed.
	More bool `json:"more"`
}

type TracedBatch struct {
	ID          string    `json:"id"`
	BatchNumber string    `json:"batch_number"`
	ProductID   string    `json:"product_id"`
	ExpiryDate  string    `json:"expiry_date"`
	Status      string    `json:"status"`
	HoldReason  string    `json:"hold_reason"`
	Quantity    float64   `json:"quantity"`
	CreatedAt   time.Time `json:"created_at"`
}

// BatchMovement is what one stock movement carried of the batch. Quantity is
// signed. A goods receipt or supplier return names its supplier; the customer
// of a sale or an invoice is on that document (ReferenceType, ReferenceID).
type BatchMovement struct {
	MovementID      string    `json:"movement_id"`
	MovedAt         time.Time `json:"moved_at"`
	MovementType    string    `json:"movement_type"`
	Quantity        float64   `json:"quantity"`
	WarehouseID     string    `json:"warehouse_id"`
	WarehouseName   string    `json:"warehouse_name"`
	VariantID       string    `json:"variant_id"`
	ItemName        string    `json:"item_name"`
	ReferenceType   string    `json:"reference_type"`
	ReferenceID     string    `json:"reference_id"`
	ReferenceNumber string    `json:"reference_number"`
	SupplierID      string    `json:"supplier_id"`
	SupplierName    string    `json:"supplier_name"`
}

// What SetBatchHold does, for a caller that says it in a word.
const (
	BatchHoldAction    = "hold"
	BatchReleaseAction = "release"
)

// SetBatchHoldRequest puts a batch on hold (it can no longer be sold) or
// releases it.
type SetBatchHoldRequest struct {
	BatchID string `json:"batch_id"`
	Hold    bool   `json:"hold"`
	// Action says hold or release in place of Hold.
	Action string `json:"action,omitempty"`
	// Reason is required to hold a batch.
	Reason string `json:"reason,omitempty"`
}

type SetBatchHoldResponse struct {
	BatchID string `json:"batch_id"`
	Status  string `json:"status"`
}
