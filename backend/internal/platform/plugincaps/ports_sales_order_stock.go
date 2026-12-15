package plugincaps

import "context"

// CapSalesOrderStock is the capability key for the stock a confirmed sales
// order sets aside (inventory module).
const CapSalesOrderStock = "inventory.sales_order_stock"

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
	// ReleaseSalesOrderStock returns everything the order still holds to
	// available stock.
	ReleaseSalesOrderStock(ctx context.Context, orderID string) error
}
