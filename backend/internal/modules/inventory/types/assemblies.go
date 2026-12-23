package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ListMakeableItemsRequest asks which products a warehouse can make from
// their parts. Search narrows them by name.
type ListMakeableItemsRequest struct {
	WarehouseID string `json:"warehouse_id"`
	Search      string `json:"search,omitempty"`
}

// ListMakeableItemsResponse lists at most 200 items; More says there are
// others a search would find.
type ListMakeableItemsResponse struct {
	Items []MakeableItem `json:"items"`
	More  bool           `json:"more"`
}

// MakeableItem is a product kept in stock (or one of its variants) that has a
// list of parts.
type MakeableItem struct {
	ProductID     string  `json:"product_id"`
	VariantID     string  `json:"variant_id"`
	Name          string  `json:"name"`
	UnitOfMeasure string  `json:"unit_of_measure"`
	OnHand        float64 `json:"on_hand"`
	// CanMake is how many the warehouse has the parts for, as many as LimitedBy
	// allows. Problem says why none can be made whatever the stock.
	CanMake   float64 `json:"can_make"`
	LimitedBy string  `json:"limited_by"`
	Problem   string  `json:"problem"`
}

type PreviewMakeItemsRequest struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	WarehouseID string  `json:"warehouse_id"`
	Quantity    float64 `json:"quantity"`
}

// PreviewMakeItemsResponse is what making the quantity would take. The costs
// are missing for a caller whose role hides what products cost.
type PreviewMakeItemsResponse struct {
	Name          string `json:"name"`
	UnitOfMeasure string `json:"unit_of_measure"`
	// TracksSerials and TracksBatches say what the finished item has to name.
	TracksSerials bool                `json:"tracks_serials"`
	TracksBatches bool                `json:"tracks_batches"`
	CanMake       float64             `json:"can_make"`
	Parts         []MakeItemsPartNeed `json:"parts"`
	UnitCost      *float64            `json:"unit_cost,omitempty"`
	TotalCost     *float64            `json:"total_cost,omitempty"`
}

type MakeItemsPartNeed struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"variant_id"`
	Name      string `json:"name"`
	// PerUnit is what one finished unit takes, Quantity what all of them take
	// and Short how much of that is missing from the warehouse.
	PerUnit       float64  `json:"per_unit"`
	Quantity      float64  `json:"quantity"`
	OnHand        float64  `json:"on_hand"`
	Short         float64  `json:"short"`
	TracksSerials bool     `json:"tracks_serials"`
	TracksBatches bool     `json:"tracks_batches"`
	UnitCost      *float64 `json:"unit_cost,omitempty"`
}

// MakeItemsRequest makes a quantity of a product from its parts. ID is a UUID
// the client keeps across retries.
type MakeItemsRequest struct {
	ID          string  `json:"id"`
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id,omitempty"`
	WarehouseID string  `json:"warehouse_id"`
	Quantity    float64 `json:"quantity"`
	// SerialNumbers, or BatchNumber and ExpiryDate, name the finished units of
	// a tracked product.
	SerialNumbers []string `json:"serial_numbers,omitempty"`
	BatchNumber   string   `json:"batch_number,omitempty"`
	ExpiryDate    string   `json:"expiry_date,omitempty"`
	// Parts name the units of the parts tracked by serial number. Batches are
	// chosen by the server, earliest expiry first.
	Parts []MakeItemsPart `json:"parts,omitempty"`
	Notes string          `json:"notes,omitempty"`
}

type MakeItemsPart struct {
	ProductID     string   `json:"product_id"`
	VariantID     string   `json:"variant_id,omitempty"`
	SerialNumbers []string `json:"serial_numbers"`
}

// UndoMadeItemsRequest takes the made items out of stock and puts their parts
// back. WarehouseID is where they were made.
type UndoMadeItemsRequest struct {
	ID          string `json:"id"`
	WarehouseID string `json:"warehouse_id"`
	Reason      string `json:"reason"`
}

type ListMadeItemsRequest struct {
	WarehouseID string `json:"warehouse_id,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Offset      int    `json:"offset,omitempty"`
}

type ListMadeItemsResponse struct {
	Items []MadeItems `json:"items"`
	Total int64       `json:"total"`
}

const (
	MadeItemsMade   = "made"
	MadeItemsUndone = "undone"
)

// MadeItems is one time a product was made from its parts.
type MadeItems struct {
	ID            string          `json:"id"`
	Number        string          `json:"number"`
	ProductID     string          `json:"product_id"`
	VariantID     string          `json:"variant_id"`
	Name          string          `json:"name"`
	WarehouseID   string          `json:"warehouse_id"`
	WarehouseName string          `json:"warehouse_name"`
	Quantity      float64         `json:"quantity"`
	Status        string          `json:"status"`
	UnitCost      *float64        `json:"unit_cost,omitempty"`
	TotalCost     *float64        `json:"total_cost,omitempty"`
	SerialNumbers []string        `json:"serial_numbers"`
	BatchNumber   string          `json:"batch_number"`
	ExpiryDate    string          `json:"expiry_date"`
	Notes         string          `json:"notes"`
	MadeAt        time.Time       `json:"made_at"`
	UndoneAt      *time.Time      `json:"undone_at"`
	UndoReason    string          `json:"undo_reason"`
	Parts         []MadeItemsPart `json:"parts"`
}

type MadeItemsPart struct {
	ProductID     string                  `json:"product_id"`
	VariantID     string                  `json:"variant_id"`
	Name          string                  `json:"name"`
	Quantity      float64                 `json:"quantity"`
	UnitCost      *float64                `json:"unit_cost,omitempty"`
	SerialNumbers []string                `json:"serial_numbers"`
	Batches       []plugincaps.StockBatch `json:"batches"`
}
