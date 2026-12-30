package types

import "time"

// GetStockValueAsOfRequest asks what the company's stock was worth at the end
// of a day (YYYY-MM-DD, in the company's time zone); today is its value now.
type GetStockValueAsOfRequest struct {
	AsOf string `json:"as_of"`
}

// StockValueRow is one product or variant in one warehouse at the end of the
// day, in getInventoryValuation's shape.
type StockValueRow struct {
	ProductID      string  `json:"product_id"`
	VariantID      string  `json:"product_variant_id,omitempty"`
	ProductName    string  `json:"product_name"`
	WarehouseID    string  `json:"warehouse_id"`
	WarehouseName  string  `json:"warehouse_name"`
	Quantity       float64 `json:"quantity"`
	UnitCost       float64 `json:"unit_cost"`
	TotalValue     float64 `json:"total_value"`
	NegativeStock  bool    `json:"negative_stock,omitempty"`
	CostUnknown    bool    `json:"cost_unknown"`
	ProductDeleted bool    `json:"product_deleted,omitempty"`
}

// StockValueLateEntries are the movements of the day or before it that were
// entered after its closing value was recorded: not in the rows, but in the
// ledger, whose entries carry the movements' own dates.
type StockValueLateEntries struct {
	Count    int64   `json:"count"`
	Quantity float64 `json:"quantity"`
	Value    float64 `json:"value"`
}

// StockValueAccount compares the stock carried in one inventory account with
// the account's ledger balance at the end of the same day.
type StockValueAccount struct {
	AccountID     string  `json:"account_id,omitempty"`
	AccountCode   string  `json:"account_code,omitempty"`
	AccountName   string  `json:"account_name"`
	StockValue    float64 `json:"stock_value"`
	LedgerBalance float64 `json:"ledger_balance"`
	Difference    float64 `json:"difference"`
}

type GetStockValueAsOfResponse struct {
	AsOf            string          `json:"as_of"`
	ValuationMethod string          `json:"valuation_method"`
	Rows            []StockValueRow `json:"rows"`
	// TotalValue is the stock in the warehouses (the rows).
	TotalValue float64 `json:"total_value"`
	// Estimated: no closing value was recorded for the day in time, so the
	// quantities were worked back from the position at ValuedAt and valued at
	// that moment's costs.
	Estimated bool      `json:"estimated"`
	ValuedAt  time.Time `json:"valued_at"`
	// InTransitValue is stock on its way between warehouses that day.
	InTransitValue float64               `json:"in_transit_value"`
	LateEntries    StockValueLateEntries `json:"late_entries"`
	// ClosingValue is the rows, the stock in transit and the late entries.
	ClosingValue float64 `json:"closing_value"`
	// Accounts is left out for a caller who may not see the ledger, and when
	// finance is not in use.
	Accounts []StockValueAccount `json:"accounts,omitempty"`
}
