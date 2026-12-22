package types

// GetProductSupplyRequest asks how many of each product its parts are enough
// for. WarehouseID limits it to one warehouse.
type GetProductSupplyRequest struct {
	ProductIDs  []string `json:"product_ids"`
	WarehouseID string   `json:"warehouse_id,omitempty"`
}

// ProductSupply is how many units of a product (or of a variant with parts of
// its own) the parts in one warehouse are enough for.
type ProductSupply struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"variant_id"`
	// Bundle is true for one sold from its parts, false for one made ahead.
	Bundle        bool   `json:"bundle"`
	WarehouseID   string `json:"warehouse_id"`
	WarehouseName string `json:"warehouse_name"`
	// UnitOfMeasure is the product's unit. Available is not rounded to whole
	// ones: a mix sold by weight is not.
	UnitOfMeasure string  `json:"unit_of_measure"`
	Available     float64 `json:"available"`
	// LimitedBy is the part that runs out first.
	LimitedBy string `json:"limited_by"`
	// Problem says why none can be made or sold at all, or is empty.
	Problem string `json:"problem"`
}

// GetProductSupplyResponse lists the products made of parts; the others are
// left out.
type GetProductSupplyResponse struct {
	Items []ProductSupply `json:"items"`
}
