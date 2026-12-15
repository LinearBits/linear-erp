package plugincaps

// PromotionLineItemDTO is a cart line used by the promotion engine capability port.
type PromotionLineItemDTO struct {
	ProductID string  `json:"product_id"`
	VariantID string  `json:"variant_id"`
	Quantity  float64 `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
	LineTotal float64 `json:"line_total,omitempty"`
}

// ApplyPromotionsRequest is the neutral promotion-engine input DTO.
type ApplyPromotionsRequest struct {
	TenantID   string                 `json:"tenant_id"`
	CompanyID  string                 `json:"company_id"`
	CustomerID string                 `json:"customer_id"`
	Channel    string                 `json:"channel,omitempty"`
	Total      float64                `json:"total"`
	Items      []PromotionLineItemDTO `json:"items"`
	Coupons    []string               `json:"coupons"`
}

// PromotionMatch describes one applied promotion line.
type PromotionMatch struct {
	PromotionID   string  `json:"promotion_id"`
	PromotionName string  `json:"promotion_name"`
	Type          string  `json:"type"`
	Discount      float64 `json:"discount"`
	Description   string  `json:"description"`
}

// ApplyPromotionsResponse is the neutral promotion-engine output DTO.
type ApplyPromotionsResponse struct {
	Items             []PromotionLineItemDTO `json:"items,omitempty"`
	AppliedPromotions []PromotionMatch       `json:"applied_promotions"`
	TotalDiscount     float64                `json:"total_discount"`
	CartTotal         float64                `json:"cart_total"`
	FinalTotal        float64                `json:"final_total"`
}
