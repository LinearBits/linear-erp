package types

// ReorderPlan is what to move between warehouses and what to buy so nothing
// stays at or below its reorder level.
type ReorderPlan struct {
	Transfers []TransferSuggestion `json:"transfers"`
	Purchases []PurchaseSuggestion `json:"purchases"`
}

// TransferSuggestion moves what one warehouse can spare to one that is low.
type TransferSuggestion struct {
	FromWarehouseID string `json:"from_warehouse_id"`
	ToWarehouseID   string `json:"to_warehouse_id"`
	ProductID       string `json:"product_id"`
	VariantID       string `json:"product_variant_id,omitempty"`
	Name            string `json:"name"`
	VariantName     string `json:"variant_name,omitempty"`
	SKU             string `json:"sku,omitempty"`
	// OnHand and Threshold are the receiving warehouse's.
	OnHand    float64 `json:"on_hand"`
	Threshold float64 `json:"threshold"`
	// Spare is what the sending warehouse holds over what it wants itself.
	Spare    float64 `json:"spare"`
	Quantity float64 `json:"quantity"`
}

// PurchaseSuggestion is an item to order from its usual supplier. Quantity is
// 0 when open orders already bring enough.
type PurchaseSuggestion struct {
	ProductID   string `json:"product_id"`
	VariantID   string `json:"product_variant_id,omitempty"`
	Name        string `json:"name"`
	VariantName string `json:"variant_name,omitempty"`
	SKU         string `json:"sku,omitempty"`
	// WarehouseID is the warehouse that is low by its own level; empty when
	// the company as a whole is.
	WarehouseID string `json:"warehouse_id,omitempty"`
	// SupplierID is the product's usual supplier, when it has one.
	SupplierID string  `json:"supplier_id,omitempty"`
	OnHand     float64 `json:"on_hand"`
	Threshold  float64 `json:"threshold"`
	// OnOrder is what open orders and transfers still bring.
	OnOrder  float64 `json:"on_order"`
	Quantity float64 `json:"quantity"`
	// Priority is how pressing the company's own reorder rule says it is.
	Priority string `json:"priority,omitempty"`
	// UnitCost is the supplier's listed price for one unit, else the
	// product's cost; Listed tells them apart. CostHidden: the caller's role
	// does not show product costs, and the supplier lists no price.
	UnitCost   float64 `json:"unit_cost"`
	Listed     bool    `json:"listed"`
	CostHidden bool    `json:"cost_hidden,omitempty"`
	// The supplier's own pack, when the listed price is for one: Quantity is
	// then rounded up to whole packs.
	Unit         string  `json:"unit_of_measure,omitempty"`
	UnitsPerPack float64 `json:"units_per_pack,omitempty"`
	PackQuantity float64 `json:"pack_quantity,omitempty"`
	PackPrice    float64 `json:"pack_price,omitempty"`
	LeadTimeDays int     `json:"lead_time_days,omitempty"`
}

// DraftReorderRequest drafts purchase orders, one for each supplier and
// warehouse. RequestID is the caller's id for the click, kept across retries:
// a retry returns the orders of the first. Without Lines the plan as it stands
// is ordered.
type DraftReorderRequest struct {
	RequestID string        `json:"request_id"`
	Lines     []ReorderLine `json:"lines,omitempty"`
}

// ReorderLine is an item to order. In packs, PackQuantity of Unit; else
// Quantity. A line without a price takes the supplier's, else the product's
// cost.
type ReorderLine struct {
	ProductID    string   `json:"product_id"`
	VariantID    string   `json:"product_variant_id,omitempty"`
	WarehouseID  string   `json:"warehouse_id,omitempty"`
	SupplierID   string   `json:"supplier_id"`
	Description  string   `json:"description,omitempty"`
	Quantity     float64  `json:"quantity,omitempty"`
	UnitPrice    *float64 `json:"unit_price,omitempty"`
	Unit         string   `json:"unit_of_measure,omitempty"`
	UnitsPerPack float64  `json:"units_per_pack,omitempty"`
	PackQuantity float64  `json:"pack_quantity,omitempty"`
	PackPrice    *float64 `json:"pack_price,omitempty"`
}

// DraftReorderResult lists the drafted orders and what was left out.
type DraftReorderResult struct {
	Orders  []DraftedOrder    `json:"orders"`
	Skipped []SkippedSupplier `json:"skipped,omitempty"`
}

type DraftedOrder struct {
	ID          string `json:"id"`
	OrderNumber string `json:"order_number"`
	SupplierID  string `json:"supplier_id"`
	WarehouseID string `json:"warehouse_id,omitempty"`
	Lines       int    `json:"lines"`
}

// SkippedSupplier is a supplier no order was drafted to, or, without one, the
// items no supplier is set for.
type SkippedSupplier struct {
	SupplierID string `json:"supplier_id,omitempty"`
	Items      int    `json:"items"`
	Reason     string `json:"reason"`
}

// CompanyRef names a company across tenants.
type CompanyRef struct{ TenantID, CompanyID string }

// OpenOrderKey is an item on order for a warehouse, or for none.
type OpenOrderKey struct {
	ProductID, VariantID, WarehouseID string
}

// RequestLine is an item someone asked for, in the product's own unit.
type RequestLine struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"product_variant_id,omitempty"`
	Description string  `json:"description,omitempty"`
	Quantity    float64 `json:"quantity"`
	// The purchase order that brings it, once a buyer raised one.
	PurchaseOrderID string `json:"purchase_order_id,omitempty"`
	OrderNumber     string `json:"order_number,omitempty"`
}

// OrderRequestRequest turns lines of a purchase request into draft orders.
type OrderRequestRequest struct {
	RequestID string             `json:"purchase_request_id"`
	Lines     []OrderRequestLine `json:"lines"`
}

// OrderRequestLine sends one line of the request, by its place in it (from 0),
// to a supplier. Quantity is what was asked for when it is left out.
type OrderRequestLine struct {
	Line       int     `json:"line"`
	SupplierID string  `json:"supplier_id"`
	Quantity   float64 `json:"quantity,omitempty"`
}

// OrderRequestResult names the drafted orders and where the request stands.
type OrderRequestResult struct {
	Status string         `json:"status"`
	Orders []DraftedOrder `json:"orders"`
}

// DecideRequestRequest declines, cancels or reopens a purchase request.
type DecideRequestRequest struct {
	RequestID string `json:"purchase_request_id"`
	// Action is decline, cancel or reopen.
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}
