package plugincaps

import "context"

// CapSalesOrderStock is the capability key for the stock a confirmed sales
// order sets aside (inventory module).
const CapSalesOrderStock = "inventory.sales_order_stock"

// SalesOrderLineStock is the stock behind one line of a sales order. Lines of
// one product share what is held and free, the first line first.
type SalesOrderLineStock struct {
	// Line is the line's position on the order, from 0.
	Line int
	// Stocked is false for a line that takes nothing out of stock.
	Stocked   bool
	ToShip    float64
	Held      float64
	Available float64
}

// Waiting is how much of the line has no stock set aside for it.
func (l SalesOrderLineStock) Waiting() float64 {
	if !l.Stocked || l.ToShip-l.Held <= 1e-6 {
		return 0
	}
	return l.ToShip - l.Held
}

// SalesDeliveryPart is one part of the bundles on a line of a delivery.
type SalesDeliveryPart struct {
	// Line is the line's position on the delivery, from 0.
	Line      int     `json:"line"`
	ProductID string  `json:"product_id"`
	VariantID string  `json:"product_variant_id"`
	Name      string  `json:"name"`
	SKU       string  `json:"sku"`
	Quantity  float64 `json:"quantity"`
}

// SalesOrderStockPort holds and frees the stock of a sales order, in the
// caller's transaction. The holds are placed under the order's id with no
// expiry, so the till and other orders cannot sell those units, and the
// order's invoice consumes them when it ships the goods.
type SalesOrderStockPort interface {
	// HoldSalesOrderStock sets aside the order's stocked lines in warehouseID
	// (the company's default warehouse when empty). A line short of stock is
	// refused, unless it may be sold below zero: then what is available is
	// held. Calling it again brings the holds to the order's lines.
	HoldSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error
	// HoldAvailableSalesOrderStock is HoldSalesOrderStock for an order that may
	// wait for stock: a line short of it holds what there is.
	HoldAvailableSalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) error
	// TrimSalesOrderStock returns what the order holds beyond what it still has
	// to ship to available stock.
	TrimSalesOrderStock(ctx context.Context, order map[string]any) error
	// ReleaseSalesOrderStock returns everything the order still holds to
	// available stock.
	ReleaseSalesOrderStock(ctx context.Context, orderID string) error
	// LockSalesOrderStock locks the stock that changes when documentID, an
	// invoice of the order or a delivery of it, brings its goods back and the
	// order holds its lines again in warehouseID. The caller of both locks it
	// first, with the order locked, so that all of it is taken in one order.
	// Without a documentID it locks what the order holds and its lines, for a
	// caller that books money before it lets go of the goods.
	LockSalesOrderStock(ctx context.Context, order map[string]any, warehouseID, documentID string) error
	// KeepSetAsideBundles records what the order's bundles are made of now. Its
	// goods are put aside for the customer today, and handed over as they are,
	// whatever a bundle is made of by then.
	KeepSetAsideBundles(ctx context.Context, order map[string]any) error
	// SalesOrderStock is, line by line, what the order still has to ship, what
	// it has set aside of it, and what warehouseID (the company's default when
	// empty) has free besides.
	SalesOrderStock(ctx context.Context, order map[string]any, warehouseID string) ([]SalesOrderLineStock, error)
	// ShipSalesDelivery takes the delivery's stocked lines out of its
	// warehouse, once, using what its order set aside, and keeps their cost on
	// the goods delivered, not invoiced account until an invoice bills them
	// (InvoiceStockPort). order carries what its lines had delivered with this
	// delivery counted in.
	ShipSalesDelivery(ctx context.Context, delivery, order map[string]any) error
	// ReturnSalesDelivery puts back what ShipSalesDelivery took out, at the
	// cost it left at. The caller refuses it once an invoice bills the goods.
	ReturnSalesDelivery(ctx context.Context, delivery map[string]any) error
	// SalesDeliveryParts are what the bundles on the delivery's lines are made
	// of: as they were sent, or as they are now while it has not been.
	SalesDeliveryParts(ctx context.Context, delivery map[string]any) ([]SalesDeliveryPart, error)
}

// SalesOrderWaits reports whether a line of the order has no stock set aside
// for part of what it still has to ship.
func SalesOrderWaits(ctx context.Context, port SalesOrderStockPort, order map[string]any) (bool, error) {
	lines, err := port.SalesOrderStock(ctx, order, "")
	if err != nil {
		return false, err
	}
	for _, line := range lines {
		if line.Waiting() > 0 {
			return true, nil
		}
	}
	return false, nil
}
