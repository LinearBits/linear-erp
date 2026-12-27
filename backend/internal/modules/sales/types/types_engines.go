package types

import (
	"github.com/shopspring/decimal"
)

// --- Pricing Engine DTOs ---

type ResolvePriceRequest struct {
	TenantID            string   `json:"tenant_id"`
	CompanyID           string   `json:"company_id"`
	ProductID           string   `json:"product_id"`
	VariantID           string   `json:"variant_id"`
	CustomerID          string   `json:"customer_id"`
	CustomerGroupID     string   `json:"customer_group_id"`
	PriceListID         string   `json:"price_list_id"`
	ActivePriceListID   *string  `json:"active_price_list_id"`
	DefaultPriceListID  string   `json:"default_price_list_id"`
	PriceListFilterMode string   `json:"price_list_filter_mode,omitempty"`
	AllowedPriceListIDs []string `json:"allowed_price_list_ids,omitempty"`
	Quantity            float64  `json:"quantity"`
	Channel             string   `json:"channel"`
	Region              string   `json:"region"`
}

type ResolvePriceResponse struct {
	ProductID   string          `json:"product_id"`
	VariantID   string          `json:"variant_id,omitempty"`
	BasePrice   decimal.Decimal `json:"base_price"`
	FinalPrice  decimal.Decimal `json:"final_price"`
	PriceSource string          `json:"price_source"`
	Quantity    float64         `json:"quantity"`
	LineTotal   decimal.Decimal `json:"line_total"`
	// Error is set on a bulk-price item that could not be resolved.
	Error string `json:"error,omitempty"`
}

type ResolveBulkPricesRequest struct {
	TenantID           string                `json:"tenant_id"`
	CompanyID          string                `json:"company_id"`
	CustomerID         string                `json:"customer_id"`
	CustomerGroupID    string                `json:"customer_group_id"`
	ActivePriceListID  *string               `json:"active_price_list_id"`
	DefaultPriceListID string                `json:"default_price_list_id"`
	Region             string                `json:"region"`
	Channel            string                `json:"channel"`
	Items              []ResolvePriceRequest `json:"items"`
}

type ResolveBulkPricesResponse struct {
	Items []ResolvePriceResponse `json:"items"`
}

// --- Promotion Engine DTOs ---

type ApplyPromotionsRequest struct {
	TenantID   string          `json:"tenant_id"`
	CompanyID  string          `json:"company_id"`
	CustomerID string          `json:"customer_id"`
	Channel    string          `json:"channel,omitempty"`
	Total      decimal.Decimal `json:"total"`
	Items      []LineItemDTO   `json:"items"`
	Coupons    []string        `json:"coupons"`
}

type LineItemDTO struct {
	ProductID string          `json:"product_id"`
	VariantID string          `json:"variant_id"`
	Quantity  float64         `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
	LineTotal decimal.Decimal `json:"line_total,omitempty"`
}

type ApplyPromotionsResponse struct {
	Items             []LineItemDTO    `json:"items,omitempty"`
	AppliedPromotions []PromotionMatch `json:"applied_promotions"`
	TotalDiscount     decimal.Decimal  `json:"total_discount"`
	CartTotal         decimal.Decimal  `json:"cart_total"`
	FinalTotal        decimal.Decimal  `json:"final_total"`
	// Rejected says, per active promotion that did not apply, why.
	Rejected map[string]string `json:"rejected,omitempty"`
	// LeftOut are the promotions the cart had but for a rule of the company's
	// own, with the rule's reason: the person at the till is told.
	LeftOut []PromotionLeftOut `json:"left_out,omitempty"`
}

type PromotionLeftOut struct {
	PromotionID   string `json:"promotion_id"`
	PromotionName string `json:"promotion_name"`
	Reason        string `json:"reason"`
}

type PromotionMatch struct {
	PromotionID   string          `json:"promotion_id"`
	PromotionName string          `json:"promotion_name"`
	Type          string          `json:"type"`
	Discount      decimal.Decimal `json:"discount"`
	Description   string          `json:"description"`
	// Lines is how the server splits Discount over the cart lines the
	// promotion applies to; checkout places it on the same lines.
	Lines []PromotionLineShare `json:"lines,omitempty"`
}

// PromotionLineShare is the part of a promotion's discount one cart line
// carries. Index is the line's position in the request's items.
type PromotionLineShare struct {
	Index    int             `json:"index"`
	Discount decimal.Decimal `json:"discount"`
}

// --- Loyalty Engine DTOs ---

type CalculateLoyaltyPointsRequest struct {
	TenantID   string          `json:"tenant_id"`
	CompanyID  string          `json:"company_id"`
	CustomerID string          `json:"customer_id"`
	Amount     decimal.Decimal `json:"amount"`
	Channel    string          `json:"channel,omitempty"`
}

type CalculateLoyaltyPointsResponse struct {
	CustomerID      string          `json:"customer_id"`
	Amount          decimal.Decimal `json:"amount"`
	PointsRate      decimal.Decimal `json:"points_rate"`
	Tier            string          `json:"tier"`
	Multiplier      decimal.Decimal `json:"multiplier"`
	PointsEarned    decimal.Decimal `json:"points_earned"`
	PreviousBalance decimal.Decimal `json:"previous_balance"`
	NewBalance      decimal.Decimal `json:"new_balance"`
}
