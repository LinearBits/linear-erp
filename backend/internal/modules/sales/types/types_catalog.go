package types

import (
	"time"

	"github.com/shopspring/decimal"
)

type Receipt struct {
	BaseModel
	SaleID              string `json:"sale_id"               db:"sale_id"`
	ReceiptNumber       string `json:"receipt_number"        db:"receipt_number"`
	ReceiptType         string `json:"receipt_type"          db:"receipt_type"`
	Format              string `json:"format"                db:"format"`
	Language            string `json:"language"              db:"language"`
	CustomerEmail       string `json:"customer_email"        db:"customer_email"`
	CustomerPhone       string `json:"customer_phone"        db:"customer_phone"`
	ReprintCount        int32  `json:"reprint_count"         db:"reprint_count"`
	ReprintAuthorizedBy string `json:"reprint_authorized_by" db:"reprint_authorized_by"`
	ReprintReason       string `json:"reprint_reason"        db:"reprint_reason"`
	CustomFooterMessage string `json:"custom_footer_message" db:"custom_footer_message"`
}

type ReceiptTemplate struct {
	BaseModel
	Name               string `json:"name"                db:"name"`
	TemplateType       string `json:"template_type"       db:"template_type"`
	HeaderText         string `json:"header_text"         db:"header_text"`
	FooterText         string `json:"footer_text"         db:"footer_text"`
	PaperSize          string `json:"paper_size"          db:"paper_size"`
	FontSize           string `json:"font_size"           db:"font_size"`
	PromotionalMessage string `json:"promotional_message" db:"promotional_message"`
	CustomCSS          string `json:"custom_css"          db:"custom_css"`
	IsDefault          bool   `json:"is_default"          db:"is_default"`
	IsActive           bool   `json:"is_active"           db:"is_active"`
}

type PriceList struct {
	BaseModel
	Name             string     `json:"name"                       db:"name"`
	Currency         string     `json:"currency"                   db:"currency"`
	Status           string     `json:"status"                     db:"status"`
	CustomerGroupID  string     `json:"customer_group_id"          db:"customer_group_id"`
	CustomerGroupIDs []string   `json:"customer_group_ids"         db:"customer_group_ids"`
	Priority         int        `json:"priority"                   db:"priority"`
	EffectiveFrom    *time.Time `json:"effective_from,omitempty"   db:"effective_from"`
	EffectiveTo      *time.Time `json:"effective_to,omitempty"     db:"effective_to"`
	IsDefault        bool       `json:"is_default"                 db:"is_default"`
}

type Promotion struct {
	BaseModel
	Name               string          `json:"name"                  db:"name"`
	Description        string          `json:"description"           db:"description"`
	Status             string          `json:"status"                db:"status"`
	PromotionType      string          `json:"promotion_type"        db:"promotion_type"`
	DiscountValue      decimal.Decimal `json:"discount_value"        db:"discount_value"`
	MinOrderAmount     decimal.Decimal `json:"min_order_amount"      db:"min_order_amount"`
	MaxDiscountAmount  decimal.Decimal `json:"max_discount_amount"   db:"max_discount_amount"`
	MaxUses            int32           `json:"max_uses"              db:"max_uses"`
	MaxUsesPerCustomer int32           `json:"max_uses_per_customer" db:"max_uses_per_customer"`
	CurrentUses        int32           `json:"current_uses"          db:"current_uses"`
	StartsAt           *time.Time      `json:"starts_at,omitempty"   db:"starts_at"`
	EndsAt             *time.Time      `json:"ends_at,omitempty"     db:"ends_at"`
	BuyQuantity        float64         `json:"buy_quantity"          db:"buy_quantity"`
	GetQuantity        float64         `json:"get_quantity"          db:"get_quantity"`
	Tiers              []PromotionTier `json:"tiers"                 db:"tiers"`
	AppliesTo          string          `json:"applies_to"            db:"applies_to"`
	ProductIDs         []string        `json:"product_ids"           db:"product_ids"`
	CategoryIDs        []string        `json:"category_ids"          db:"category_ids"`
	CustomerGroupIDs   []string        `json:"customer_group_ids"    db:"customer_group_ids"`
	CustomerSegmentIDs []string        `json:"customer_segment_ids"  db:"customer_segment_ids"`
	Stackable          bool            `json:"stackable"             db:"stackable"`
	Priority           int32           `json:"priority"              db:"priority"`
	CouponCode         string          `json:"coupon_code"           db:"coupon_code"`
	RequiresCouponCode bool            `json:"requires_coupon_code"  db:"requires_coupon_code"`
}

type PromotionTier struct {
	MinAmount  decimal.Decimal `json:"min_amount"`
	Percentage decimal.Decimal `json:"percentage"`
}

type Coupon struct {
	BaseModel
	Code           string          `json:"code"                 db:"code"`
	Name           string          `json:"name"                 db:"name"`
	Status         string          `json:"status"               db:"status"`
	DiscountType   string          `json:"discount_type"        db:"discount_type"`
	DiscountValue  decimal.Decimal `json:"discount_value"       db:"discount_value"`
	MinOrderAmount decimal.Decimal `json:"min_order_amount"     db:"min_order_amount"`
	MaxUses        int32           `json:"max_uses"             db:"max_uses"`
	CurrentUses    int32           `json:"current_uses"         db:"current_uses"`
	// MaxUsesPerCustomer caps one customer's uses (0: no limit).
	MaxUsesPerCustomer int32      `json:"max_uses_per_customer" db:"max_uses_per_customer"`
	ValidFrom          *time.Time `json:"valid_from,omitempty" db:"valid_from"`
	ValidTo            *time.Time `json:"valid_to,omitempty"   db:"valid_to"`
}

type PriceListItem struct {
	BaseModel
	PriceListID string          `json:"price_list_id" db:"price_list_id"`
	ProductID   string          `json:"product_id"    db:"product_id"`
	Price       decimal.Decimal `json:"price"         db:"price"`
}

type QuantityBreak struct {
	BaseModel
	ProductID   string          `json:"product_id"   db:"product_id"`
	MinQuantity float64         `json:"min_quantity" db:"min_quantity"`
	Price       decimal.Decimal `json:"price"        db:"price"`
}
