package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// Rows the POS init payload returns, in the shape their tables store them.

type Customer struct {
	store.BaseModel
	CustomerNumber   string  `json:"customer_number"   db:"customer_number"`
	FullName         string  `json:"full_name"         db:"full_name"`
	FirstName        string  `json:"first_name"        db:"first_name"`
	LastName         string  `json:"last_name"         db:"last_name"`
	Email            string  `json:"email"             db:"email"`
	Phone            string  `json:"phone"             db:"phone"`
	Mobile           string  `json:"mobile"            db:"mobile"`
	Whatsapp         string  `json:"whatsapp"          db:"whatsapp"`
	Status           string  `json:"status"            db:"status"`
	CustomerType     string  `json:"customer_type"     db:"customer_type"`
	CustomerCategory string  `json:"customer_category" db:"customer_category"`
	Address          string  `json:"address"           db:"address"`
	City             string  `json:"city"              db:"city"`
	State            string  `json:"state"             db:"state"`
	Country          string  `json:"country"           db:"country"`
	PostalCode       string  `json:"postal_code"       db:"postal_code"`
	PaymentTerms     string  `json:"payment_terms"     db:"payment_terms"`
	LoyaltyTier      string  `json:"loyalty_tier"      db:"loyalty_tier"`
	LoyaltyPoints    float64 `json:"loyalty_points"    db:"loyalty_points"`
	TotalOrders      int32   `json:"total_orders"      db:"total_orders"`
	TotalPurchases   float64 `json:"total_purchases"   db:"total_purchases"`
	AccountBalance   float64 `json:"account_balance"   db:"account_balance"` // receivable: what the customer owes
	// StoreCreditBalance is store credit the store owes the customer; only the
	// store_credit tender spends it and it never offsets AccountBalance.
	StoreCreditBalance float64  `json:"store_credit_balance" db:"store_credit_balance"`
	CreditLimit        float64  `json:"credit_limit"      db:"credit_limit"`
	AllowCredit        bool     `json:"allow_credit"      db:"allow_credit"`
	Tags               []string `json:"tags"              db:"tags"`
	Notes              string   `json:"notes"             db:"notes"`
	CustomerGroupID    string   `json:"customer_group_id" db:"customer_group_id"`
}

type PriceList struct {
	store.BaseModel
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

type Coupon struct {
	store.BaseModel
	Code             string     `json:"code"                  db:"code"`
	PromotionID      string     `json:"promotion_id"          db:"promotion_id"`
	Status           string     `json:"status"                db:"status"`
	MaxUses          int32      `json:"max_uses"              db:"max_uses"`
	CurrentUses      int32      `json:"current_uses"          db:"current_uses"`
	ValidFrom        *time.Time `json:"valid_from,omitempty"  db:"valid_from"`
	ValidUntil       *time.Time `json:"valid_until,omitempty" db:"valid_until"`
	MinOrderAmount   float64    `json:"min_order_amount"      db:"min_order_amount"`
	CustomerID       string     `json:"customer_id,omitempty" db:"customer_id"`
	SingleUse        bool       `json:"single_use"            db:"single_use"`
	Description      string     `json:"description"           db:"description"`
	DiscountType     string     `json:"discount_type"         db:"discount_type"`
	DiscountValue    float64    `json:"discount_value"        db:"discount_value"`
	CustomerGroupIDs []string   `json:"customer_group_ids"    db:"customer_group_ids"`
}

type Promotion struct {
	store.BaseModel
	Name              string          `json:"name"                 db:"name"`
	Description       string          `json:"description"          db:"description"`
	Status            string          `json:"status"               db:"status"`
	DiscountType      string          `json:"discount_type"        db:"discount_type"`
	DiscountValue     float64         `json:"discount_value"       db:"discount_value"`
	MinPurchaseAmount float64         `json:"min_purchase_amount"  db:"min_purchase_amount"`
	MaxDiscount       float64         `json:"max_discount"         db:"max_discount"`
	MaxUses           int32           `json:"max_uses"             db:"max_uses"`
	CurrentUses       int32           `json:"current_uses"         db:"current_uses"`
	ValidFrom         *time.Time      `json:"valid_from,omitempty" db:"valid_from"`
	ValidTo           *time.Time      `json:"valid_to,omitempty"   db:"valid_to"`
	BuyQuantity       float64         `json:"buy_quantity"         db:"buy_quantity"`
	GetQuantity       float64         `json:"get_quantity"         db:"get_quantity"`
	CustomerGroupIDs  []string        `json:"customer_group_ids"   db:"customer_group_ids"`
	Tiers             []PromotionTier `json:"tiers"                db:"tiers"`
}

type PromotionTier struct {
	MinAmount  float64 `json:"min_amount"`
	Percentage float64 `json:"percentage"`
}

// Product is a catalog products row plus the register's stock of it.
type Product struct {
	catalogrow.Product
	// StockQuantity is the on-hand stock in the register's warehouse (all
	// variants for a product with variants), read from its stock levels.
	StockQuantity float64 `json:"stock_quantity" db:"-"`
	// HasVariants marks a product that sells only as one of its variants.
	HasVariants bool `json:"has_variants" db:"-"`
}

// ProductVariant is a catalog product_variants row plus the register's stock
// of it.
type ProductVariant struct {
	catalogrow.ProductVariant
	// StockQuantity is the variant's on-hand stock in the register's
	// warehouse, read from its stock levels.
	StockQuantity float64 `json:"stock_quantity" db:"-"`
}

type Category struct {
	store.BaseModel
	ParentID    string   `json:"parent_id"   db:"parent_id"`
	Code        string   `json:"code"        db:"code"`
	Name        string   `json:"name"        db:"name"`
	Description string   `json:"description" db:"description"`
	Tags        []string `json:"tags"        db:"tags"`
	IsActive    bool     `json:"is_active"   db:"is_active"`
}

type Brand struct {
	store.BaseModel
	Code        string   `json:"code"        db:"code"`
	Name        string   `json:"name"        db:"name"`
	Description string   `json:"description" db:"description"`
	LogoURL     string   `json:"logo_url"    db:"logo_url"`
	Tags        []string `json:"tags"        db:"tags"`
	IsActive    bool     `json:"is_active"   db:"is_active"`
}
