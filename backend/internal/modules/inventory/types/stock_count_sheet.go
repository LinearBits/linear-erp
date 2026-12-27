package types

import "time"

// Which lines of a full count nobody counted are settled when it is finished.
const (
	// BlankLinesKeep leaves them uncounted: their stock stays as it is.
	BlankLinesKeep = "keep"
	// BlankLinesZero counts them as nothing found.
	BlankLinesZero = "zero"
)

// How a line sent to saveStockCountLines ended.
const (
	CountLineSaved = "saved"
	// CountLineChanged: somebody else counted it since the caller last saw it.
	CountLineChanged = "changed"
	CountLineRefused = "refused"
)

type StartStockCountRequest struct {
	// ID is the client's id for the count (a UUID), kept across retries.
	ID          string `json:"id,omitempty"`
	WarehouseID string `json:"warehouse_id"`
	CountType   string `json:"count_type,omitempty"`
	Notes       string `json:"notes,omitempty"`
	// CategoryID and BinPrefix narrow the count to a part of the warehouse:
	// the products of a category (and the ones under it), and the items whose
	// bin starts with the prefix.
	CategoryID string `json:"category_id,omitempty"`
	BinPrefix  string `json:"bin_prefix,omitempty"`
}

type StartStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	CountNumber  string `json:"count_number"`
	Status       string `json:"status"`
	Lines        int64  `json:"lines"`
}

// CountedBatch is what was counted, or what the books held, of one batch.
type CountedBatch struct {
	BatchNumber string  `json:"batch_number"`
	ExpiryDate  string  `json:"expiry_date,omitempty"`
	Quantity    float64 `json:"quantity"`
}

// StockCountEntry is what somebody counted of one item.
type StockCountEntry struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"product_variant_id,omitempty"`
	// CountedQuantity is the whole count in the item's own unit. Without it,
	// serial numbers or batches the line goes back to not counted.
	CountedQuantity *float64 `json:"counted_quantity,omitempty"`
	// CountedAt is when the shelf was counted: now when empty, never before
	// the count was started nor after now.
	CountedAt string `json:"counted_at,omitempty"`
	// SeenCountedAt is the counted_at the caller last saw on the line, empty
	// for a line it saw uncounted. When another person counted the line since,
	// it is left as it is and answered as changed. Left out, the later count
	// wins.
	SeenCountedAt *string `json:"seen_counted_at,omitempty"`
	// What of the quantity was counted in packs, and the pieces outside them.
	UnitOfMeasure string   `json:"unit_of_measure,omitempty"`
	PackQuantity  *float64 `json:"pack_quantity,omitempty"`
	LooseQuantity *float64 `json:"loose_quantity,omitempty"`
	// The units found of an item kept by serial number or batch.
	SerialNumbers []string       `json:"serial_numbers,omitempty"`
	Batches       []CountedBatch `json:"batches,omitempty"`
	Notes         string         `json:"notes,omitempty"`
}

type SaveStockCountLinesRequest struct {
	StockCountID string            `json:"stock_count_id"`
	Lines        []StockCountEntry `json:"lines"`
}

// StockCountLine is one line of a count sheet.
type StockCountLine struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"product_variant_id,omitempty"`
	// Expected is what the books held when the shelf was counted, or hold now
	// while it is not. Left out of a blind count.
	Expected        *float64       `json:"expected,omitempty"`
	CountedQuantity *float64       `json:"counted_quantity,omitempty"`
	CountedAt       *time.Time     `json:"counted_at,omitempty"`
	CountedBy       string         `json:"counted_by,omitempty"`
	UnitOfMeasure   string         `json:"unit_of_measure,omitempty"`
	UnitsPerPack    float64        `json:"units_per_pack,omitempty"`
	PackQuantity    float64        `json:"pack_quantity,omitempty"`
	SerialNumbers   []string       `json:"serial_numbers,omitempty"`
	Batches         []CountedBatch `json:"batches,omitempty"`
	Notes           string         `json:"notes,omitempty"`
	// Added: a counter added the item; the books did not expect it here.
	Added bool `json:"added,omitempty"`
	// TracksSerials and TracksBatches: the line is counted by naming units.
	TracksSerials bool `json:"tracks_serials,omitempty"`
	TracksBatches bool `json:"tracks_batches,omitempty"`
}

type SavedStockCountLine struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"product_variant_id,omitempty"`
	Status    string `json:"status"`
	// Message says why the line was refused.
	Message string `json:"message,omitempty"`
	// Line is the line as it is stored now, nil when the item is not (or no
	// longer) on the sheet.
	Line *StockCountLine `json:"line,omitempty"`
}

type SaveStockCountLinesResponse struct {
	Lines []SavedStockCountLine `json:"lines"`
	// People names who counted, by user id.
	People map[string]string `json:"people"`
}

type GetStockCountSheetRequest struct {
	StockCountID string `json:"stock_count_id"`
	// After is the next cursor of the previous page.
	After string `json:"after,omitempty"`
	Size  int    `json:"size,omitempty"`
	// ChangedSince is the as_of of an earlier read: only the lines somebody
	// changed since then come back.
	ChangedSince string `json:"changed_since,omitempty"`
}

// StockCountPart is the part of the warehouse a count covers.
type StockCountPart struct {
	CategoryID   string `json:"category_id,omitempty"`
	CategoryName string `json:"category_name,omitempty"`
	BinPrefix    string `json:"bin_prefix,omitempty"`
}

type GetStockCountSheetResponse struct {
	StockCountID string         `json:"stock_count_id"`
	CountNumber  string         `json:"count_number"`
	WarehouseID  string         `json:"warehouse_id"`
	CountType    string         `json:"count_type"`
	Status       string         `json:"status"`
	Part         StockCountPart `json:"part"`
	StartedAt    time.Time      `json:"started_at"`
	Notes        string         `json:"notes,omitempty"`
	// AsOf is the server's time at the read.
	AsOf  time.Time        `json:"as_of"`
	Blind bool             `json:"blind,omitempty"`
	Lines []StockCountLine `json:"lines"`
	// Next is empty on the last page.
	Next string `json:"next,omitempty"`
	// Total and Counted are of the whole sheet.
	Total   int64             `json:"total"`
	Counted int64             `json:"counted"`
	People  map[string]string `json:"people"`
}

type GetStockCountUnitsRequest struct {
	StockCountID string `json:"stock_count_id"`
	ProductID    string `json:"product_id"`
	VariantID    string `json:"product_variant_id,omitempty"`
}

// GetStockCountUnitsResponse is what the books say of a tracked item now, to
// count against. A blind count gets the batches without their quantities, and
// no serial numbers.
type GetStockCountUnitsResponse struct {
	TracksSerials bool           `json:"tracks_serials"`
	TracksBatches bool           `json:"tracks_batches"`
	SerialNumbers []string       `json:"serial_numbers"`
	Batches       []CountedBatch `json:"batches"`
	Blind         bool           `json:"blind,omitempty"`
}

type CompleteStockCountRequest struct {
	StockCountID string `json:"stock_count_id"`
	// BlankLines settles the lines of a full count nobody counted: "keep" or
	// "zero". Without it such a count is refused. Other kinds of count always
	// keep them.
	BlankLines string `json:"blank_lines,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type CompleteStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	Status       string `json:"status"`
	Counted      int    `json:"counted"`
	NotCounted   int    `json:"not_counted"`
	// ApprovalNote is why the company's own rule wants the count approved in
	// the Approvals inbox.
	ApprovalNote string `json:"approval_note,omitempty"`
}

type ReopenStockCountRequest struct {
	StockCountID string `json:"stock_count_id"`
}

type ReopenStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	Status       string `json:"status"`
}
