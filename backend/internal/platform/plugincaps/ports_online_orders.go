package plugincaps

import "context"

// A restaurant's guests order from its public page (the pos module keeps those
// orders) at the prices the till charges (sales works them out), and the till
// sale that takes the money finishes the order. Each side is a capability of
// the module that owns it.
const (
	// CapOrderQuotes prices an order as checkout would, without selling it.
	CapOrderQuotes = "sales.order_quotes"
	// CapOnlineOrders ties an online order to the one sale that paid for it.
	CapOnlineOrders = "pos.online_orders"
)

// OrderQuoteLine is one line to price: no customer, no discount, the unit the
// product is sold in.
type OrderQuoteLine struct {
	ProductID         string
	VariantID         string
	Quantity          float64
	ModifierOptionIDs []string
}

// OrderQuoteAmount is what a quoted line costs, at its catalog tax setting.
type OrderQuoteAmount struct {
	Unit  float64
	Gross float64
}

// OrderQuote is what checkout would charge for the lines. Total is Subtotal and
// ServiceCharge, and Tax as well when PricesIncludeTax is false.
type OrderQuote struct {
	Currency         string
	PricesIncludeTax bool
	Lines            []OrderQuoteAmount
	Subtotal         float64
	ServiceCharge    float64
	Tax              float64
	Total            float64
}

// OrderQuotePort is the till's price list and arithmetic for an order nobody
// has rung up yet.
type OrderQuotePort interface {
	// QuoteOrder prices lines sold as orderType (dine_in, takeaway, delivery).
	// It refuses what checkout refuses: a product that is not for sale at the
	// till, a missing variant, an unknown modifier.
	QuoteOrder(ctx context.Context, orderType string, lines []OrderQuoteLine) (*OrderQuote, error)
	// ListPrices is the price of one of each item without its modifiers; 0
	// where it has none.
	ListPrices(ctx context.Context, items []OrderQuoteLine) ([]float64, error)
}

// OnlineOrderSale is the till sale that takes the money for an online order.
type OnlineOrderSale struct {
	OrderID    string
	SaleID     string
	CustomerID string
	RegisterID string
	// Replay marks a sale taken offline and sent later: the guest has paid, so
	// it is never refused.
	Replay bool
	// Total is what the sale costs without its tip. Prepaid is the part of it
	// the sale takes from what the guest paid on the ordering page.
	Total   float64
	Prepaid float64
}

// PrepaidOrderTender is the tender of a till sale that takes what a guest paid
// on the ordering page. The name has nothing of a card or of cash in it: the
// money is neither in this till's drawer nor on its card terminal.
const PrepaidOrderTender = "prepaid_order"

// OnlineOrderSalesPort is called in the transaction of the sale and of its void.
type OnlineOrderSalesPort interface {
	// OrderSold finishes the order with this sale. It refuses a second sale, and
	// an order that is not accepted or was called off.
	OrderSold(ctx context.Context, sale OnlineOrderSale) error
	// SaleVoided makes the order the sale paid for wait for payment again.
	SaleVoided(ctx context.Context, saleID string) error
}

// OnlineOrderReturnRefund describes a return refund that should go back to the
// guest's online payment card via the durable refund-job queue.
type OnlineOrderReturnRefund struct {
	SaleID   string
	ReturnID string
	Amount   float64
	Currency string
}

// OnlineOrderReturnRefundPort is optionally implemented alongside
// OnlineOrderSalesPort so a POS return of a prepaid online order queues its
// card refund inside the return transaction without performing HTTP calls.
type OnlineOrderReturnRefundPort interface {
	HasPaidOnlineOrder(ctx context.Context, saleID string) (bool, error)
	QueueReturnRefund(ctx context.Context, req OnlineOrderReturnRefund) (bool, error)
}
