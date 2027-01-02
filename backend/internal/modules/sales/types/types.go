package types

import (
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type BaseModel = store.BaseModel

type ProcessSaleRequest struct {
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	RegisterID   string `json:"register_id"`
	SessionID    string `json:"session_id"`
	// QueuedAt is set by an offline terminal replaying a queued sale: a session
	// that closed after this time still takes the sale, as a late sale.
	QueuedAt    *time.Time `json:"queued_at,omitempty"`
	CartTabID   string     `json:"cart_tab_id,omitempty"`
	CashierName string     `json:"cashier_name"`
	// SalesRepID is the employee who sold it, when that is not the cashier:
	// they earn its commission. Empty, the cashier does.
	SalesRepID     string             `json:"sales_rep_id,omitempty"`
	Items          []ProcessSaleItem  `json:"items"`
	PaymentDetails SalePaymentDetails `json:"payment_details"`
	SplitPayments  json.RawMessage    `json:"split_payments,omitempty"`
	AppliedPromos  json.RawMessage    `json:"applied_promotions,omitempty"`
	// CouponCode is the coupon the cashier applied; checkout redeems one use of
	// it inside the sale transaction. A code that is not a Coupon (e.g. a
	// promotion unlock code) is ignored here.
	CouponCode string `json:"coupon_code,omitempty"`
	// CouponDiscount is the part of Discount the client attributes to the
	// coupon. Checkout authorizes at most the server-computed coupon discount
	// (plus one minor unit); any excess is a manual discount. Optional.
	CouponDiscount *decimal.Decimal `json:"coupon_discount,omitempty"`
	// DiscountApprovalToken is a manager's approval (approval.ActionApplyDiscount,
	// bound to the session and the manual discount) for a manual discount above
	// the cashier's cap.
	DiscountApprovalToken string `json:"discount_approval_token,omitempty"`
	// TaxExemptOverride exempts the entire sale from tax when approved by a
	// manager PIN/token (approval.ActionTaxExemptOverride) with a reason.
	TaxExemptOverride      bool   `json:"tax_exempt_override,omitempty"`
	TaxExemptReason        string `json:"tax_exempt_reason,omitempty"`
	TaxExemptCertificate   string `json:"tax_exempt_certificate,omitempty"`
	TaxExemptApprovalToken string `json:"tax_exempt_approval_token,omitempty"`
	// GiftCards are the cards the sale redeems: [{card_id, amount}], amounts
	// in whole cents. GiftCardTokens maps each card_id to the redemption
	// token its PIN check (POST /giftcards/verify) returned.
	GiftCards       json.RawMessage   `json:"gift_card_redemptions,omitempty"`
	GiftCardTokens  map[string]string `json:"gift_card_tokens,omitempty"`
	PaymentMethod   string            `json:"payment_method"`
	Currency        string            `json:"currency"`
	Subtotal        decimal.Decimal   `json:"subtotal"`
	Tax             decimal.Decimal   `json:"tax"`
	Discount        decimal.Decimal   `json:"discount"`
	LoyaltyDiscount decimal.Decimal   `json:"loyalty_discount"`
	LoyaltyRedeemed decimal.Decimal   `json:"loyalty_points_redeemed"`
	Total           decimal.Decimal   `json:"total"`
	AmountReceived  decimal.Decimal   `json:"amount_received"`
	ChangeGiven     decimal.Decimal   `json:"change_given"`
	AmountToAccount decimal.Decimal   `json:"amount_to_account"`
	// TipAmount is collected on top of Total; it is not revenue (recorded as a TipEntry).
	TipAmount   decimal.Decimal `json:"tip_amount"`
	WarehouseID string          `json:"warehouse_id"`
	Notes       string          `json:"notes"`
	// VerifiedAge is the age the cashier saw on an identity document that the
	// buyer has at least. A product that needs an age check is refused without
	// it. The buyer's birth date is never sent or kept.
	VerifiedAge int `json:"verified_age,omitempty"`
	// IdempotencyKey is required: a retried checkout with the same key
	// returns the first attempt's sale instead of ringing it up again.
	IdempotencyKey string `json:"idempotency_key"`
	// OrderType is how a table-service order leaves the kitchen: dine_in,
	// takeaway or delivery. ServiceCharge is the charge the till took on it,
	// before tax is added; it is part of Total and must be the company's own
	// (Settings → POS).
	OrderType     string           `json:"order_type,omitempty"`
	ServiceCharge *decimal.Decimal `json:"service_charge,omitempty"`
	// OnlineOrderID is the order from the public page this sale takes the money
	// for. It is finished with the sale, and only once.
	OnlineOrderID string `json:"online_order_id,omitempty"`
	TenantID      string `json:"tenant_id"`
	CompanyID     string `json:"company_id"`
}

// SalePaymentDetails are the tender references a sale records beside its
// tenders.
type SalePaymentDetails struct {
	// CardReferences are the card terminal's references of the card tenders.
	CardReferences []SaleCardReference `json:"card_references,omitempty"`
	// TenderReferences are the references of the mobile wallet, bank transfer
	// and cheque tenders.
	TenderReferences []SaleTenderReference `json:"tender_references,omitempty"`
	// ExchangeReturnID is the return whose exchange credit the sale's
	// exchange_credit tender spends.
	ExchangeReturnID string `json:"exchange_return_id,omitempty"`
	// OriginalSaleID is the sale the return was taken from. Walk-in
	// exchanges must name it so a guessed return id cannot spend another
	// walk-in's credit.
	OriginalSaleID string `json:"original_sale_id,omitempty"`
}

// SaleCardReference is one card tender's terminal reference.
type SaleCardReference struct {
	Amount    decimal.Decimal `json:"amount"`
	Reference string          `json:"reference"`
}

// SaleTenderReference is one wallet, bank transfer or cheque tender's
// reference: a transaction number, or the number on the cheque.
type SaleTenderReference struct {
	Method    string          `json:"method"`
	Amount    decimal.Decimal `json:"amount"`
	Reference string          `json:"reference"`
}

type ProcessSaleItem struct {
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name,omitempty"`
	SKU         string `json:"sku,omitempty"`
	// UnitOfMeasure is the product's unit when the line was sold ("kg"), for
	// the receipt; the server fills it in.
	UnitOfMeasure string          `json:"unit_of_measure,omitempty"`
	VariantName   string          `json:"variant_name,omitempty"`
	VariantID     string          `json:"variant_id"`
	Quantity      float64         `json:"quantity"`
	UnitPrice     decimal.Decimal `json:"unit_price"`
	DiscountTotal decimal.Decimal `json:"discount_total"`
	TaxTotal      decimal.Decimal `json:"tax_total"`
	// TaxRate is the line's effective rate; Taxes splits TaxTotal per tax
	// rule (empty when no rule backs a product's own rate).
	TaxRate   float64         `json:"tax_rate,omitempty"`
	Taxes     []SaleLineTax   `json:"taxes,omitempty"`
	LineTotal decimal.Decimal `json:"line_total"`
	// PriceListID is the price list the terminal sold the line at ("" for
	// the base price); unset lets pricing pick the customer's or the default.
	PriceListID     *string `json:"price_list_id,omitempty"`
	PackageType     string  `json:"package_type"`
	UnitsPerPackage float64 `json:"units_per_package"`
	WarehouseID     string  `json:"warehouse_id"`
	// Notes is the cashier's note on the line (gift wrap, special order);
	// it stays on the sale's items JSON and prints under the receipt line.
	Notes string `json:"notes,omitempty"`
	// IsGiftCard marks a line that sells gift card value (the POS sends
	// product_id "gift_card" for an open-value card). The card is issued, or
	// GiftCardNumber topped up, inside the sale transaction.
	IsGiftCard         bool   `json:"is_gift_card,omitempty"`
	GiftCardNumber     string `json:"gift_card_number,omitempty"`
	GiftCardCustomerID string `json:"gift_card_customer_id,omitempty"`
	// SerialNumbers are the serials a serial-tracked line sells (exactly
	// Quantity of them). Batches are the batches a batch-tracked line takes
	// its units from (summing to Quantity). Both stay on the sale's items
	// JSON, which returns and voids validate against.
	SerialNumbers     []string        `json:"serial_numbers,omitempty"`
	Batches           []SaleBatchPick `json:"batches,omitempty"`
	ModifierOptionIDs []string        `json:"modifier_option_ids,omitempty"`
	// Components are what one unit of a bundle was made of when it was sold;
	// the server fills them in, and they are what leaves stock.
	Components []SaleComponent `json:"components,omitempty"`
	OpenPrice  bool            `json:"open_price,omitempty"`
	// PriceOverride marks a line whose DiscountTotal comes from a new price
	// the cashier typed, not from a discount.
	PriceOverride bool `json:"price_override,omitempty"`
	// AppointmentID charges a booking on the line: the sale bills it, so
	// completing the booking raises no invoice.
	AppointmentID string `json:"appointment_id,omitempty"`
	// IsServiceCharge marks the line the server adds for the sale's service
	// charge; a request never sends one.
	IsServiceCharge bool `json:"is_service_charge,omitempty"`
	// IsCustom marks an ad-hoc non-inventory misc/open-price line rung up at
	// the till (e.g. alteration, delivery fee, unlisted item). Taxable defaults
	// to true when nil; false exempts that line from tax.
	IsCustom bool  `json:"is_custom,omitempty"`
	Taxable  *bool `json:"taxable,omitempty"`
}

// SaleLineTax is one tax rule's part of a sale line's tax.
type SaleLineTax struct {
	RuleID string  `json:"tax_rule_id"`
	Name   string  `json:"tax_name,omitempty"`
	Rate   float64 `json:"tax_rate"`
	Amount float64 `json:"tax_amount"`
}

// SaleComponent is a part of a bundle a line sells: how much of it one unit
// takes, and the batches the whole line took it from.
type SaleComponent struct {
	ProductID string          `json:"product_id"`
	VariantID string          `json:"variant_id,omitempty"`
	Name      string          `json:"product_name,omitempty"`
	Quantity  float64         `json:"quantity"`
	Batches   []SaleBatchPick `json:"batches,omitempty"`
}

// SaleBatchPick is a quantity taken from (or returned to) one batch.
type SaleBatchPick struct {
	BatchNumber string  `json:"batch_number"`
	Quantity    float64 `json:"quantity"`
}

// SaleGiftCard is a gift card the sale issued or topped up. PIN is only set on
// the response that first issued the card.
type SaleGiftCard struct {
	CardID     string  `json:"card_id"`
	CardNumber string  `json:"card_number"`
	PIN        string  `json:"pin,omitempty"`
	Amount     float64 `json:"amount"`
	Balance    float64 `json:"balance"`
	Reloaded   bool    `json:"reloaded,omitempty"`
	// PINWithheld: a new card's PIN was shown on the first response only; a
	// replay cannot show it again, so the POS offers a manager PIN reset.
	PINWithheld bool `json:"pin_withheld,omitempty"`
}

type ProcessSaleResponse struct {
	Success       bool            `json:"success"`
	SaleID        string          `json:"sale_id"`
	InvoiceNumber string          `json:"invoice_number"`
	Total         decimal.Decimal `json:"total"`
	Sale          *Sale           `json:"sale,omitempty"`
	WasIdempotent bool            `json:"was_idempotent"`
	// GiftCards the sale issued or topped up (gift card lines).
	GiftCards []SaleGiftCard `json:"gift_cards,omitempty"`
	// Tickets are the event tickets the sale's lines issued, for the receipt.
	Tickets []plugincaps.BilledItem `json:"tickets,omitempty"`
	/** Non-fatal warnings from post-complete hooks (inventory side-effects, etc.). */
	Warnings []string `json:"warnings,omitempty"`
}

// VoidSaleRequest identifies a sale to be voided.
type VoidSaleRequest struct {
	SaleID string `json:"sale_id"`
	Reason string `json:"reason"`
	// ApprovalToken is the server-minted token returned by verifyEmployeePIN /
	// verifyManagerCredentials: the only proof of manager approval.
	ApprovalToken string `json:"approval_token"`
}

// VoidSaleResponse confirms a sale has been voided.
type VoidSaleResponse struct {
	Success bool   `json:"success"`
	SaleID  string `json:"sale_id"`
	// AlreadyVoided is set when a retried void finds the sale already voided.
	AlreadyVoided bool `json:"already_voided,omitempty"`
}

// SettleCustomerDueRequest settles an outstanding customer balance.
type SettleCustomerDueRequest struct {
	CustomerID    string          `json:"customer_id"`
	Amount        decimal.Decimal `json:"amount"`
	PaymentMethod string          `json:"payment_method"`
	Notes         string          `json:"notes"`
	Reference     string          `json:"reference"`
	CompanyID     string          `json:"company_id"`
	// IdempotencyKey dedupes a double-submitted settlement.
	IdempotencyKey string `json:"idempotency_key"`
	// RegisterID/SessionID are set when the payment is taken at a POS register;
	// a cash settlement then records a pay-in on that drawer.
	RegisterID string `json:"register_id"`
	SessionID  string `json:"session_id"`
}

// DepositStoreCreditRequest takes money from a customer as store credit (the
// POS customer dialog's "Add credit"): the payment is recorded, the drawer
// gets the cash, and the customer's store_credit_balance grows.
type DepositStoreCreditRequest struct {
	CustomerID     string          `json:"customer_id"`
	Amount         decimal.Decimal `json:"amount"`
	PaymentMethod  string          `json:"payment_method"`
	Notes          string          `json:"notes"`
	Reference      string          `json:"reference"`
	CompanyID      string          `json:"company_id"`
	IdempotencyKey string          `json:"idempotency_key"`
	RegisterID     string          `json:"register_id"`
	SessionID      string          `json:"session_id"`
}

// DepositStoreCreditResponse is the result of a store-credit deposit.
type DepositStoreCreditResponse struct {
	Success            bool    `json:"success"`
	PaymentID          string  `json:"payment_id"`
	JournalID          string  `json:"journal_id,omitempty"`
	StoreCreditBalance float64 `json:"store_credit_balance"`
	Replayed           bool    `json:"replayed,omitempty"`
}

// SettleAllocation is the part of a settlement applied to one open invoice.
type SettleAllocation struct {
	InvoiceID  string          `json:"invoice_id"`
	Amount     decimal.Decimal `json:"amount"`
	BalanceDue decimal.Decimal `json:"balance_due"`
	// SaleID is set for a POS on-account invoice.
	SaleID string `json:"sale_id,omitempty"`
}

// SettleCustomerDueResponse contains the result of a customer settlement.
type SettleCustomerDueResponse struct {
	Success     bool               `json:"success"`
	PaymentID   string             `json:"payment_id"`
	Payment     *Payment           `json:"payment,omitempty"`
	JournalID   string             `json:"journal_id,omitempty"`
	Allocations []SettleAllocation `json:"allocations"`
	// Unapplied is the part that paid no invoice and stays on the balance.
	Unapplied float64 `json:"unapplied"`
	Replayed  bool    `json:"replayed,omitempty"`
}

// GetRecentSalesRequest provides pagination for recent sale lookups.
type GetRecentSalesRequest struct {
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	Limit     int    `json:"limit"`
	CompanyID string `json:"company_id"`
}

// GetRecentSalesResponse wraps recent sales for the hub.
type GetRecentSalesResponse struct {
	Sales []Sale `json:"sales"`
	Total int64  `json:"total"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
}

// CustomerTransaction is the customer ledger row a sale charged to account
// writes.
type CustomerTransaction struct {
	store.BaseModel
	CustomerID      string
	TransactionType string
	ReferenceType   string
	ReferenceID     string
	PaymentMethod   string
	PerformedBy     string
	Amount          float64
	BalanceAfter    float64
	Notes           string
}
