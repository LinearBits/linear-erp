package plugincaps

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// sales.reporting
// ---------------------------------------------------------------------------

// CapSalesReporting is the sales module's read side for dashboards and
// reports: revenue figures over sales and returns, computed where those
// tables live.
const CapSalesReporting = "sales.reporting"

// SalesWindow selects the sales and returns in [Start, End). Sales are counted
// on their sale day; returns on the day they were made, not the sale day.
// Days are calendar days in the company timezone TZ (UTC when empty). Scope
// narrows the sales ("own records" callers) and the returns to the returns of
// those sales.
type SalesWindow struct {
	TenantID, CompanyID string
	Start, End          time.Time
	TZ                  string
	Scope               RowScope
}

// SalesDayRevenue is one day's sales, returns and net revenue.
type SalesDayRevenue struct {
	Date         string  `json:"date"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
	ReturnCount  int64   `json:"return_count"`
}

// CashierRevenue is what one cashier rang up and returned.
type CashierRevenue struct {
	CashierID    string  `json:"cashier_id"`
	CashierName  string  `json:"cashier_name"`
	Sales        float64 `json:"sales"`
	Returns      float64 `json:"returns"`
	Net          float64 `json:"net"`
	Transactions int64   `json:"transactions"`
}

// ProductRevenue is a product's quantity sold and net revenue (before tax),
// its returns taken off.
type ProductRevenue struct {
	ProductID string  `json:"product_id"`
	Name      string  `json:"name"`
	SKU       string  `json:"sku"`
	Category  string  `json:"category"`
	Quantity  float64 `json:"quantity"`
	Revenue   float64 `json:"revenue"`
}

// CategoryRevenue is a product category's quantity sold and net revenue.
type CategoryRevenue struct {
	CategoryID string  `json:"category_id"`
	Name       string  `json:"name"`
	Quantity   float64 `json:"quantity"`
	Revenue    float64 `json:"revenue"`
}

// SalesWindowTotals is a window's sales count and takings and the refunds of
// its returns.
type SalesWindowTotals struct {
	Count       int64   `json:"count"`
	Total       float64 `json:"total"`
	ReturnCount int64   `json:"return_count"`
	Returns     float64 `json:"returns"`
	Net         float64 `json:"net"`
}

// RecentDocument is one recent sale or invoice for an activity feed.
type RecentDocument struct {
	Kind     string    `json:"kind"` // sale or invoice
	ID       string    `json:"id"`
	Number   string    `json:"number"`
	Date     time.Time `json:"date"`
	Customer string    `json:"customer"`
	Total    float64   `json:"total"`
	Status   string    `json:"status"`
}

// CustomerPurchases is what one customer bought in a window: the sales that
// count toward revenue, their takings less the refunds of the returns made in
// the window, and the company-calendar days of the first and last of them
// (midnight UTC).
type CustomerPurchases struct {
	CustomerID string
	Orders     int64
	Spent      float64
	First      time.Time
	Last       time.Time
}

// SalesReportingPort is provided by the sales module (owner of sales,
// sale_items and returns). Every figure applies the window's scope; a scope
// that is not expressible in SQL fails with ErrUnsupportedRowScope.
type SalesReportingPort interface {
	// DailyRevenue is each day's sales, returns and net revenue, days with
	// neither left out, oldest first.
	DailyRevenue(ctx context.Context, w SalesWindow) ([]SalesDayRevenue, error)
	// RevenueByCashier is each cashier's sales rung up and returns processed,
	// best net first.
	RevenueByCashier(ctx context.Context, w SalesWindow) ([]CashierRevenue, error)
	// RevenueByProduct ranks products by net revenue, returns taken off: the
	// best limit of them.
	RevenueByProduct(ctx context.Context, w SalesWindow, limit int) ([]ProductRevenue, error)
	// RevenueByCategory is net product revenue per product category (an empty
	// id and name for products without one), best first.
	RevenueByCategory(ctx context.Context, w SalesWindow) ([]CategoryRevenue, error)
	// WindowTotals is the window's sales count and takings and the refunds of
	// its returns (the same sales and returns every figure reads).
	WindowTotals(ctx context.Context, w SalesWindow) (SalesWindowTotals, error)
	// WindowDocumentIDs lists the ids of the sales and returns the window's
	// figures count, for figures another module keeps about them (the
	// tenders finance recorded for them).
	WindowDocumentIDs(ctx context.Context, w SalesWindow) (saleIDs, returnIDs []string, err error)
	// RecentSales is the company's latest sales that are not drafts or held,
	// newest first (by sale date, else creation time), at most limit.
	RecentSales(ctx context.Context, tenantID, companyID string, scope RowScope, limit int) ([]RecentDocument, error)
	// PurchasesByCustomer sums the window's sales per customer, sales without
	// a customer left out, biggest spender first, at most limit customers.
	PurchasesByCustomer(ctx context.Context, w SalesWindow, limit int) ([]CustomerPurchases, error)
	// ReturnNumbers maps each of the tenant's returns among returnIDs to its
	// number ("" when it has none); returns that do not exist are left out.
	ReturnNumbers(ctx context.Context, tenantID string, returnIDs []string) (map[string]string, error)
}
