package types

// ProductComponentInput is one part of a product as it is saved: how much of
// it one unit of the product takes, in the part's own stock unit.
type ProductComponentInput struct {
	ProductID string  `json:"product_id"`
	VariantID string  `json:"variant_id,omitempty"`
	Quantity  float64 `json:"quantity"`
}

// SetProductComponentsRequest replaces the list of parts of a product, or of
// one of its variants (VariantID). An empty list removes it.
type SetProductComponentsRequest struct {
	ProductID  string                  `json:"product_id"`
	VariantID  string                  `json:"variant_id,omitempty"`
	Components []ProductComponentInput `json:"components"`
}

// GetProductComponentsRequest names the product whose parts to read.
type GetProductComponentsRequest struct {
	ProductID string `json:"product_id"`
}

// ProductComponent is one part of a product as it is shown. UnitCost is left
// out for a caller whose role hides what products cost.
type ProductComponent struct {
	ProductID     string   `json:"product_id"`
	VariantID     string   `json:"variant_id"`
	Name          string   `json:"name"`
	SKU           string   `json:"sku"`
	UnitOfMeasure string   `json:"unit_of_measure"`
	Quantity      float64  `json:"quantity"`
	UnitCost      *float64 `json:"unit_cost,omitempty"`
	TracksBatches bool     `json:"tracks_batches"`
	TracksSerials bool     `json:"tracks_serials"`
	// Problem says why the part cannot be used now ("is archived"), or is empty.
	Problem string `json:"problem"`
}

// ProductComponentList is the parts of the product (VariantID "") or of one
// variant that has a list of its own. UnitCost is what one unit's parts cost.
type ProductComponentList struct {
	VariantID  string             `json:"variant_id"`
	UnitCost   *float64           `json:"unit_cost,omitempty"`
	Components []ProductComponent `json:"components"`
}

// ProductUse is a product that another is a part of.
type ProductUse struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Bundle    bool   `json:"bundle"`
}

// ProductComponentsResponse is what a product is made of and what it is a
// part of.
type ProductComponentsResponse struct {
	ProductID string                 `json:"product_id"`
	Bundle    bool                   `json:"bundle"`
	Lists     []ProductComponentList `json:"lists"`
	PartOf    []ProductUse           `json:"part_of"`
}
