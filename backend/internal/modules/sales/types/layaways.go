package types

import "github.com/LinearBits/linear-erp/internal/platform/plugincaps"

// Layaway states, read from the sales order it is.
const (
	LayawayOpen      = "open"
	LayawayCollected = "collected"
	LayawayCancelled = "cancelled"
)

// Layaway is what a sales order set aside at a till was agreed on.
type Layaway struct {
	State string `json:"state"`
	// CollectBy is the last day to pay and collect (YYYY-MM-DD). Late is true
	// once that day is over and the goods are still here.
	CollectBy  string `json:"collect_by"`
	Late       bool   `json:"late"`
	RegisterID string `json:"register_id"`
	// KeepPercent of what was paid stays with the company if it is cancelled.
	KeepPercent  float64 `json:"keep_percent"`
	CancelReason string  `json:"cancel_reason,omitempty"`

	ID            string `json:"-"`
	SalesOrderID  string `json:"-"`
	KeepAccountID string `json:"-"`
	RequestKey    string `json:"-"`
	CreatedBy     string `json:"-"`
}

// LayawayLine is an item to set aside. The server prices it as the till would.
type LayawayLine struct {
	ProductID        string  `json:"product_id"`
	ProductVariantID string  `json:"product_variant_id,omitempty"`
	Quantity         float64 `json:"quantity"`
}

// LayawayQuoteRequest asks what the lines come to for the customer.
type LayawayQuoteRequest struct {
	RegisterID string        `json:"register_id"`
	SessionID  string        `json:"session_id"`
	CustomerID string        `json:"customer_id"`
	Lines      []LayawayLine `json:"lines"`
}

// TillOrderLine is an item of an order as the till shows it.
type TillOrderLine struct {
	// Line is its position on the order, from 0.
	Line             int     `json:"line"`
	ProductID        string  `json:"product_id"`
	ProductVariantID string  `json:"product_variant_id,omitempty"`
	Name             string  `json:"name"`
	Quantity         float64 `json:"quantity"`
	UnitPrice        float64 `json:"unit_price"`
	Total            float64 `json:"total"`
	// ToCollect is how much of it has not left the shop.
	ToCollect float64 `json:"to_collect"`
	// Tracks is serial or batch when the units have to be named to hand it over.
	Tracks string `json:"tracks,omitempty"`
	// MinAge is the age the buyer has to have, 0 for none.
	MinAge int `json:"min_age,omitempty"`
}

// LayawayQuote is what a layaway would come to and what it asks for.
type LayawayQuote struct {
	Currency string          `json:"currency"`
	Lines    []TillOrderLine `json:"lines"`
	Tax      float64         `json:"tax"`
	Total    float64         `json:"total"`
	// FirstPayment is the least to pay now, and CollectBy the last day the
	// company's rule gives.
	FirstPayment float64 `json:"first_payment"`
	CollectBy    string  `json:"collect_by"`
	KeepPercent  float64 `json:"keep_percent"`
}

// CreateLayawayRequest sets goods aside for a customer against a first payment.
type CreateLayawayRequest struct {
	RegisterID string        `json:"register_id"`
	SessionID  string        `json:"session_id"`
	CustomerID string        `json:"customer_id"`
	Lines      []LayawayLine `json:"lines"`
	// Total is what the customer was told; a price that changed since is refused.
	Total float64 `json:"total"`
	// CollectBy is no later than the company's rule allows; empty takes the last
	// day it does.
	CollectBy      string  `json:"collect_by,omitempty"`
	Amount         float64 `json:"amount"`
	PaymentMethod  string  `json:"payment_method"`
	Reference      string  `json:"reference,omitempty"`
	Notes          string  `json:"notes,omitempty"`
	IdempotencyKey string  `json:"idempotency_key"`
}

// TillOrderRequest opens a sales order or a quotation at a till.
type TillOrderRequest struct {
	RegisterID   string `json:"register_id"`
	SalesOrderID string `json:"sales_order_id,omitempty"`
	QuotationID  string `json:"quotation_id,omitempty"`
}

// TillOrder is a sales order or an accepted quotation as a till sees it: where
// its money stands and what is on it.
type TillOrder struct {
	Order OrderDeposits   `json:"order"`
	Lines []TillOrderLine `json:"lines"`
	// WarehouseID is where its goods are held.
	WarehouseID string `json:"warehouse_id,omitempty"`
}

// CreateLayawayResponse is the layaway and the first payment taken for it.
type CreateLayawayResponse struct {
	TillOrder
	Deposit plugincaps.Deposit `json:"deposit"`
}

// CollectLayawayRequest hands the goods of a paid layaway over.
type CollectLayawayRequest struct {
	RegisterID   string `json:"register_id"`
	SessionID    string `json:"session_id"`
	SalesOrderID string `json:"sales_order_id"`
	// Units name the serial numbers or batches of tracked goods.
	Units []LayawayUnits `json:"units,omitempty"`
	// VerifiedAge is the age the cashier checked the buyer to have.
	VerifiedAge int `json:"verified_age,omitempty"`
}

// LayawayUnits are the units that leave for one line of the order.
type LayawayUnits struct {
	Line          int             `json:"line"`
	SerialNumbers []string        `json:"serial_numbers,omitempty"`
	Batches       []SaleBatchPick `json:"batches,omitempty"`
}

// CollectLayawayResponse names the invoice the goods left with.
type CollectLayawayResponse struct {
	TillOrder
	InvoiceID     string `json:"invoice_id"`
	InvoiceNumber string `json:"invoice_number"`
}

// CancelLayawayRequest puts the goods back and settles what was paid: the share
// agreed on stays, the rest is paid back from the till by PaymentMethod.
type CancelLayawayRequest struct {
	RegisterID    string `json:"register_id"`
	SessionID     string `json:"session_id"`
	SalesOrderID  string `json:"sales_order_id"`
	PaymentMethod string `json:"payment_method,omitempty"`
	Reference     string `json:"reference,omitempty"`
	Reason        string `json:"reason"`
	// ApprovalToken is a manager's approval of the refund (action
	// refund_deposit, bound to the order and the amount paid back).
	ApprovalToken  string `json:"approval_token,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

// CancelLayawayResponse is what was paid back and what was kept.
type CancelLayawayResponse struct {
	TillOrder
	Refunded float64 `json:"refunded"`
	Kept     float64 `json:"kept"`
}

// ChangeLayawayDateRequest gives the customer until another day.
type ChangeLayawayDateRequest struct {
	SalesOrderID string `json:"sales_order_id"`
	CollectBy    string `json:"collect_by"`
}

// FindTillOrdersRequest looks for the orders a till can take money for: by
// number, name or phone, or a customer's. Without either it lists the goods set
// aside and the orders that ask for a deposit.
type FindTillOrdersRequest struct {
	RegisterID string `json:"register_id"`
	Query      string `json:"query,omitempty"`
	CustomerID string `json:"customer_id,omitempty"`
	// Layaways lists only goods set aside.
	Layaways bool `json:"layaways,omitempty"`
}

// TillOrderRow is one order found.
type TillOrderRow struct {
	Document     string  `json:"document"`
	ID           string  `json:"id"`
	Number       string  `json:"number"`
	Status       string  `json:"status"`
	CustomerID   string  `json:"customer_id"`
	CustomerName string  `json:"customer_name"`
	Currency     string  `json:"currency"`
	Total        float64 `json:"total"`
	Paid         float64 `json:"paid"`
	LeftToPay    float64 `json:"left_to_pay"`
	CollectBy    string  `json:"collect_by,omitempty"`
	Late         bool    `json:"late,omitempty"`
}

// FindTillOrdersResponse lists them, the first to be collected first.
type FindTillOrdersResponse struct {
	Items   []TillOrderRow `json:"items"`
	HasMore bool           `json:"has_more"`
	// LayawayOn is whether the company sets goods aside at its tills.
	LayawayOn bool `json:"layaway_on"`
}
