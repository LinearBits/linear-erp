package sale

import (
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// Tender is one resolved payment line of a sale.
type Tender struct {
	Method string
	Amount decimal.Decimal
}

// Params holds the validated, parsed fields from a sale payload.
type Params struct {
	SaleID        string
	InvoiceNumber string
	TenantID      string
	CompanyID     string
	Items         []types.ProcessSaleItem
	Subtotal      decimal.Decimal
	Tax           decimal.Decimal
	Discount      decimal.Decimal
	Total         decimal.Decimal
	PaymentMethod string
	// PaymentDetails is the sale's payment_details JSON, built by the server
	// from the request's tender fields (split_payments, gift_card_redemptions,
	// loyalty, tip, card references, exchange return).
	PaymentDetails []byte
	// ExchangeReturnID is the return an exchange_credit tender is drawn from.
	ExchangeReturnID string
	// OriginalSaleID is the sale that return was taken from (walk-in bind).
	OriginalSaleID string
	AmountReceived decimal.Decimal
	ChangeGiven    decimal.Decimal
	// Currency is the company base currency; amounts round to its minor
	// units. PricesIncludeTax says catalog prices include tax (backed out per
	// line). Both are set by resolveSalePricing.
	Currency         string
	PricesIncludeTax bool
	CustomerID       string
	CustomerName     string
	RegisterID       string
	SessionID        string
	// QueuedAt is when an offline terminal queued the sale; LateSale marks a
	// sale booked on a session that closed after it was queued.
	QueuedAt *time.Time
	LateSale bool
	// Objections collects what rules of the company say against a sale an
	// offline till has made already; nil for a sale they can still refuse.
	Objections *[]types.RuleObjection
	// CartTabID is the POS cart tab the sale was rung up in; its stock holds
	// are consumed first (plugincaps.POSHoldReference).
	CartTabID   string
	CashierID   string
	CashierName string
	// SalesRepID is the employee named as having sold it; empty, the cashier did.
	SalesRepID   string
	AmountToAcct decimal.Decimal
	// CreditRuledAt is what the customer owed when the company's own credit
	// rule let AmountToAcct through; nil when their credit limit decides.
	CreditRuledAt *float64
	TipAmount     decimal.Decimal
	// Tenders are the server-resolved tender lines (net of change) summing to
	// Total+TipAmount; nil until resolveSaleTenders runs.
	Tenders []Tender
	// CashNet / CardNet are the drawer-cash and card portions of Tenders.
	CashNet     decimal.Decimal
	CardNet     decimal.Decimal
	WarehouseID string
	Notes       string
	// VerifiedAge is the age the cashier checked the buyer to have; AgeCheck
	// is what the sale records of it, set only when a product needs the check.
	VerifiedAge int
	AgeCheck    *types.SaleAgeCheck
	// OrderType is dine_in, takeaway, delivery or empty; ServiceCharge is the
	// charge the till took on it, checked by serviceChargeFor.
	OrderType     string
	ServiceCharge decimal.Decimal
	// OnlineOrderID is the online order the sale takes the money for.
	OnlineOrderID string
	AppliedPromos []byte
	// LogicApplied are the published rules that decided the sale, recorded
	// server-side while it is checked; never read from the request.
	LogicApplied []logicinvoke.Decision
	CouponCode   string
	// CouponDiscount is the client's coupon share of Discount (nil when not sent).
	CouponDiscount *decimal.Decimal
	// DiscountApprovalToken approves a manual discount above the cashier's cap.
	DiscountApprovalToken string
	// TaxExemptOverride requests an order-level tax exemption; always requires
	// a manager-approved TaxExemptApprovalToken and non-empty TaxExemptReason.
	TaxExemptOverride      bool
	TaxExemptReason        string
	TaxExemptCertificate   string
	TaxExemptApprovalToken string
	TaxExemptRecord        *types.SaleTaxExemptOverride
	// GiftCardTokens are the redemption tokens of the redeemed gift cards, by card id.
	GiftCardTokens map[string]string
	IdempotencyKey string
	// RequestHash fingerprints the checkout request (RequestHash).
	RequestHash string
	// CouponApplied is the discount the sale's coupon gave, as verified by
	// the server (0 when it gave none).
	CouponApplied float64
	// ManualDiscount is the cashier-entered part of the discount (beyond
	// verified promotions and coupons); DiscountApprovedBy is the manager who
	// approved it over the cashier's limit. Both are server-derived.
	ManualDiscount     float64
	DiscountApprovedBy string
	Now                time.Time
	ProductByID        map[string]*types.Product
	SaleItems          []types.SaleItem
}
