package types

import "time"

// --- Valuation Engine DTOs ---

type CalculateInventoryValuationRequest struct {
	TenantID    string   `json:"tenant_id"`
	CompanyID   string   `json:"company_id"`
	Method      string   `json:"method,omitempty"` // weighted_average (the only costing method)
	ProductID   string   `json:"product_id,omitempty"`
	ProductIDs  []string `json:"-"`
	WarehouseID string   `json:"warehouse_id,omitempty"`
}

type CalculateInventoryValuationResponse struct {
	Method         string             `json:"method"`
	Items          []ValuationItemDTO `json:"items"`
	TotalValuation float64            `json:"total_valuation"`
	ProductCount   int                `json:"product_count"`
}

type ValuationItemDTO struct {
	ProductID      string  `json:"product_id"`
	Method         string  `json:"method"`
	TotalQuantity  float64 `json:"total_quantity"`
	TotalValuation float64 `json:"total_valuation"`
	UnitCost       float64 `json:"unit_cost"`
	// InTransitQuantity and InTransitValuation are the part of the totals
	// shipped on transfers not yet received (company-wide valuation only).
	InTransitQuantity  float64 `json:"in_transit_quantity,omitempty"`
	InTransitValuation float64 `json:"in_transit_valuation,omitempty"`
}

// GetCOGSReportRequest is an inclusive date range (YYYY-MM-DD); empty = open.
type GetCOGSReportRequest struct {
	DateFrom string `json:"date_from,omitempty"`
	DateTo   string `json:"date_to,omitempty"`
}

type COGSReportRow struct {
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	SKU         string  `json:"sku"`
	Category    string  `json:"category"`
	UnitsSold   float64 `json:"units_sold"`
	COGS        float64 `json:"cogs"`
	AvgUnitCost float64 `json:"avg_unit_cost"`
}

type GetCOGSReportResponse struct {
	Rows      []COGSReportRow `json:"rows"`
	TotalCOGS float64         `json:"total_cogs"`
	Truncated bool            `json:"truncated,omitempty"`
}

type CreateStockCountRequest struct {
	// ID is the client's id for the count (a UUID), kept across retries: a
	// retry of a count already recorded returns it instead of a second.
	ID          string           `json:"id,omitempty"`
	WarehouseID string           `json:"warehouse_id"`
	Notes       string           `json:"notes"`
	TenantID    string           `json:"tenant_id"`
	CompanyID   string           `json:"company_id"`
	CountedAt   string           `json:"counted_at,omitempty"`
	CountType   string           `json:"count_type,omitempty"`
	Status      string           `json:"status,omitempty"`
	Items       []map[string]any `json:"items,omitempty"`
	// SnapshotAt is when the count sheet was loaded (getWarehouseStock's
	// as_of): each line expects the stock it held then, so sales and receipts
	// while the shelves are counted are not taken for count differences.
	// Empty: the stock when the count is recorded.
	SnapshotAt string `json:"snapshot_at,omitempty"`
}

type CreateStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	WarehouseID  string `json:"warehouse_id"`
	Status       string `json:"status"`
	// ApprovalNote is why the company's own rule wants the count approved in
	// the Approvals inbox.
	ApprovalNote string `json:"approval_note,omitempty"`
}

type ApproveStockCountRequest struct {
	StockCountID string `json:"stock_count_id"`
}

type ApproveStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	// Status is approved, or pending_approval when the company's own rule sent
	// the count to its approvers, for the reason in ApprovalNote.
	Status       string `json:"status"`
	ApprovedBy   string `json:"approved_by"`
	ApprovalNote string `json:"approval_note,omitempty"`
}

type CancelStockCountRequest struct {
	StockCountID string `json:"stock_count_id"`
}

type CancelStockCountResponse struct {
	StockCountID string `json:"stock_count_id"`
	Status       string `json:"status"`
}

type GetWarehouseStockRequest struct {
	WarehouseID string `json:"warehouse_id"`
	ProductID   string `json:"product_id,omitempty"`
	Page        int    `json:"page"`
	Size        int    `json:"size"`
}

type GetWarehouseStockResponse struct {
	Items []StockLevelResponse `json:"items"`
	Total int64                `json:"total"`
	// AsOf is the server time the quantities were read: a count sheet sends
	// it back as snapshot_at.
	AsOf time.Time `json:"as_of"`
	// Blind: the caller counts blind (the company's blind counts are on and
	// the caller cannot approve counts), so the quantities are left out.
	Blind bool `json:"blind,omitempty"`
}
