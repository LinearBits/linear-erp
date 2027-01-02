package types

import (
	"encoding/json"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/store"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type Sale struct {
	store.BaseModel
	SaleNumber   string `json:"sale_number"               db:"sale_number"`
	CustomerID   string `json:"customer_id"               db:"customer_id"`
	CustomerName string `json:"customer_name"             db:"customer_name"`
	RegisterID   string `json:"register_id"               db:"register_id"`
	SessionID    string `json:"session_id"                db:"session_id"`
	CashierID    string `json:"cashier_id"                db:"cashier_id"`
	CashierName  string `json:"cashier_name"              db:"cashier_name"`
	// SalesRepID is the employee named as having sold it; empty, the cashier did.
	SalesRepID        string          `json:"sales_rep_id,omitempty"    db:"sales_rep_id"`
	Status            string          `json:"status"                    db:"status"`
	PaymentMethod     string          `json:"payment_method"            db:"payment_method"`
	PaymentDetails    json.RawMessage `json:"payment_details,omitempty" db:"-"`
	Currency          string          `json:"currency"                  db:"currency"` // ISO 4217 code (e.g. USD); default USD
	Subtotal          float64         `json:"subtotal"                  db:"subtotal"`
	Tax               float64         `json:"tax"                       db:"tax"`
	Discount          float64         `json:"discount"                  db:"discount"`
	Total             float64         `json:"total"                     db:"total"`
	AmountReceived    float64         `json:"amount_received"           db:"amount_received"`
	ChangeGiven       float64         `json:"change_given"              db:"change_given"`
	Items             json.RawMessage `json:"items"                     db:"items"`
	AppliedPromotions json.RawMessage `json:"applied_promotions"        db:"applied_promotions"`
	// TaxBreakdown is the per-component tax breakdown ([]finance.TaxBreakdownItem)
	// extracted from the sale's tax_control payload (B-021). Not a typed DB column —
	// it is persisted inside raw_payload via json.Marshal(sale) under "tax_breakdown".
	TaxBreakdown json.RawMessage `json:"tax_breakdown,omitempty" db:"-"`
	// LogicApplied are the published rules that decided the sale, persisted
	// inside raw_payload under "logic_applied".
	LogicApplied   []logicinvoke.Decision `json:"logic_applied,omitempty" db:"-"`
	Tags           []string               `json:"tags"                      db:"tags"`
	Notes          string                 `json:"notes"                     db:"notes"`
	VoidedAt       *time.Time             `json:"voided_at,omitempty"       db:"voided_at"`
	VoidedByID     string                 `json:"voided_by_id,omitempty"    db:"voided_by_id"`
	VoidReason     string                 `json:"void_reason,omitempty"     db:"void_reason"`
	IdempotencyKey string                 `json:"idempotency_key,omitempty" db:"idempotency_key"`
	// RequestHash fingerprints the checkout request the idempotency key was
	// first used for.
	RequestHash string `json:"request_hash,omitempty" db:"request_hash"`
	// LateSale marks an offline sale replayed after its force-closed session
	// closed; the session-window trigger lets only these sales (persisted in
	// raw_payload under "late_sale") fall after the session's closed_at.
	LateSale bool `json:"late_sale,omitempty" db:"-"`
	// AgeCheck is the check of the buyer's age, for a sale that needed one,
	// persisted in raw_payload under "age_check".
	AgeCheck *SaleAgeCheck `json:"age_check,omitempty" db:"-"`
	// TaxExemptOverride records an approved order-level tax exemption, persisted
	// in raw_payload under "tax_exempt_override".
	TaxExemptOverride *SaleTaxExemptOverride `json:"tax_exempt_override,omitempty" db:"-"`
	// OrderType is dine_in, takeaway or delivery for a table-service order.
	OrderType string `json:"order_type,omitempty" db:"order_type"`
}

// SaleTaxExemptOverride is the audited record of a manager-approved order-level
// tax exemption taken at the till.
type SaleTaxExemptOverride struct {
	Reason      string `json:"reason"`
	Certificate string `json:"certificate,omitempty"`
	ApprovedBy  string `json:"approved_by,omitempty"`
}

// SaleAgeCheck is what a sale keeps of the buyer's age check: the age the
// products needed, the age the cashier saw proof of, and whose till it was.
// Verified is false only for an offline sale handed over without a check.
type SaleAgeCheck struct {
	MinAge      int      `json:"min_age"`
	VerifiedAge int      `json:"verified_age"`
	Verified    bool     `json:"verified"`
	CashierID   string   `json:"cashier_id,omitempty"`
	CashierName string   `json:"cashier_name,omitempty"`
	Products    []string `json:"products"`
}

// RuleObjection is what a rule of the company says against a sale or a return
// that had taken place when it was asked. The record keeps it in raw_payload
// under "rule_objections". Rule is empty for a limit of Settings → POS.
type RuleObjection struct {
	Rule      string `json:"rule,omitempty"`
	RuleTitle string `json:"rule_title,omitempty"`
	Message   string `json:"message"`
}

func (s *Sale) Validate() error {
	if s.ID == "" {
		return apperr.Validation("sale id is required")
	}
	if s.TenantID == "" {
		return apperr.Validation("sale tenant_id is required")
	}
	if s.CompanyID == "" {
		return apperr.Validation("sale company_id is required")
	}
	if len(s.Items) == 0 {
		return apperr.Validation("sale must have at least one item")
	}
	var parsedItems []json.RawMessage
	if err := json.Unmarshal(s.Items, &parsedItems); err != nil || len(parsedItems) == 0 {
		return apperr.Validation("sale must have at least one item")
	}
	if s.Status == "" {
		return apperr.Validation("sale status is required")
	}
	if s.Total < 0 {
		return apperr.Validation("sale total must not be negative")
	}
	return nil
}

// CouponRedemption records one use of a coupon on a sale. Checkout inserts it
// and a void marks it released. A generic write cannot.
type CouponRedemption struct {
	store.BaseModel
	CouponID       string     `json:"coupon_id" db:"coupon_id"`
	SaleID         string     `json:"sale_id" db:"sale_id"`
	CustomerID     string     `json:"customer_id,omitempty" db:"customer_id"`
	DiscountAmount float64    `json:"discount_amount" db:"discount_amount"`
	Released       bool       `json:"released" db:"released"`
	ReleasedAt     *time.Time `json:"released_at,omitempty" db:"released_at"`
}

// SalePromotionClaim records one use of a promotion on a sale. Checkout inserts
// it and a void marks it released. A generic write cannot.
type SalePromotionClaim struct {
	store.BaseModel
	SaleID      string     `json:"sale_id" db:"sale_id"`
	PromotionID string     `json:"promotion_id" db:"promotion_id"`
	CustomerID  string     `json:"customer_id,omitempty" db:"customer_id"`
	Released    bool       `json:"released" db:"released"`
	ReleasedAt  *time.Time `json:"released_at,omitempty" db:"released_at"`
}

type SaleItem struct {
	store.BaseModel
	SaleID           string  `json:"sale_id"            db:"sale_id"`
	ProductID        string  `json:"product_id"         db:"product_id"`
	ProductVariantID string  `json:"product_variant_id" db:"product_variant_id"`
	ItemName         string  `json:"item_name"          db:"item_name"`
	Quantity         float64 `json:"quantity"           db:"quantity"`
	UnitPrice        float64 `json:"unit_price"         db:"unit_price"`
	DiscountTotal    float64 `json:"discount_total"     db:"discount_total"`
	TaxTotal         float64 `json:"tax_total"          db:"tax_total"`
	LineTotal        float64 `json:"line_total"         db:"line_total"`
}
