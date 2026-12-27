package repository

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ReportingPort computes the revenue figures dashboards and reports read
// (plugincaps.SalesReportingPort) over sales, sale_items and returns.
type ReportingPort struct {
	pool db.Pool
}

// NewReportingPort returns the sales.reporting capability over pool.
func NewReportingPort(pool db.Pool) *ReportingPort {
	return &ReportingPort{pool: pool}
}

var _ plugincaps.SalesReportingPort = (*ReportingPort)(nil)

// revenueSaleStatuses are the sales that count toward revenue. Refunded and
// partially refunded sales count on their sale day; their returns come off
// on the days they were made, so every figure reports the same net.
const revenueSaleStatuses = `('completed', 'partially_refunded', 'refunded')`

// windowCTE defines s (the window's sales: gross, customer, cashier, day) and
// r (the window's returns: refund, the sale's customer, cashier, lines, day). A sale counts at its grand
// total; voided, cancelled and pending sales do not count, nor do voided
// returns.
//
// A sale's day is its sale_date, or created_at when it has none. The window
// compares the two columns themselves: under row-level security a range on
// COALESCE(sale_date, created_at) cannot use an index, so "today" read every
// sale of the company.
func windowCTE(w plugincaps.SalesWindow) (string, []any, error) {
	tz := w.TZ
	if tz == "" {
		tz = "UTC"
	}
	args := []any{w.TenantID, w.CompanyID, w.Start, w.End, tz}
	saleScope, scopeArgs, err := w.Scope.SQLPredicates("sales", len(args)+1)
	if err != nil {
		return "", nil, err
	}
	returnScope, _, _ := w.Scope.SQLPredicates("os", len(args)+1)
	args = append(args, scopeArgs...)

	var saleExtra, retExtra string
	if regID := strings.TrimSpace(w.RegisterID); regID != "" {
		pNum := strconv.Itoa(len(args) + 1)
		args = append(args, regID)
		saleExtra += ` AND sales.register_id = $` + pNum
		retExtra += ` AND COALESCE(NULLIF(ret.register_id, ''), os.register_id, '') = $` + pNum
	}
	if whID := strings.TrimSpace(w.WarehouseID); whID != "" {
		pNum := strconv.Itoa(len(args) + 1)
		args = append(args, whID)
		saleExtra += ` AND EXISTS (SELECT 1 FROM registers reg WHERE reg.id = sales.register_id AND reg.tenant_id = $1 AND reg.warehouse_id = $` + pNum + `)`
		retExtra += ` AND EXISTS (SELECT 1 FROM registers reg WHERE reg.id = COALESCE(NULLIF(ret.register_id, ''), os.register_id) AND reg.tenant_id = $1 AND reg.warehouse_id = $` + pNum + `)`
	}

	sql := `
		WITH s AS (
			SELECT sales.id,
				COALESCE(sales.customer_id, '') AS customer_id,
				COALESCE(sales.register_id, '') AS register_id,
				COALESCE(NULLIF(sales.cashier_id, ''), sales.created_by, '') AS cashier_id,
				COALESCE(sales.cashier_name, '') AS cashier_name,
				COALESCE(sales.total, 0) AS gross,
				(COALESCE(sales.sale_date, sales.created_at) AT TIME ZONE $5) AS local_ts,
				(COALESCE(sales.sale_date, sales.created_at) AT TIME ZONE $5)::date AS day
			FROM sales
			WHERE sales.tenant_id = $1
				AND sales.company_id = $2
				AND ((sales.sale_date >= $3 AND sales.sale_date < $4)
					OR (sales.sale_date IS NULL AND sales.created_at >= $3 AND sales.created_at < $4))
				AND LOWER(COALESCE(sales.status, '')) IN ` + revenueSaleStatuses + `
				AND sales.deleted_at IS NULL` + saleScope + saleExtra + `
		), r AS (
			SELECT ret.id,
				ret.sale_id,
				COALESCE(os.customer_id, '') AS customer_id,
				COALESCE(NULLIF(ret.register_id, ''), os.register_id, '') AS register_id,
				COALESCE(NULLIF(ret.cashier_id, ''), ret.created_by, '') AS cashier_id,
				COALESCE(ret.cashier_name, '') AS cashier_name,
				COALESCE(ret.total, 0) AS refunded,
				CASE WHEN jsonb_typeof(ret.items) = 'array' THEN ret.items ELSE '[]'::jsonb END AS items,
				(COALESCE(ret.return_date, ret.returned_at, ret.created_at) AT TIME ZONE $5) AS local_ts,
				(COALESCE(ret.return_date, ret.returned_at, ret.created_at) AT TIME ZONE $5)::date AS day
			FROM returns ret
			JOIN sales os ON os.id = ret.sale_id AND os.tenant_id = ret.tenant_id
			WHERE ret.tenant_id = $1
				AND ret.company_id = $2
				AND ret.deleted_at IS NULL
				AND LOWER(COALESCE(ret.status, '')) = 'completed'
				AND ret.voided_at IS NULL AND ret.voided IS DISTINCT FROM true
				AND COALESCE(ret.return_date, ret.returned_at, ret.created_at) >= $3
				AND COALESCE(ret.return_date, ret.returned_at, ret.created_at) < $4` + returnScope + retExtra + `
		)`
	return sql, args, nil
}

// nextWindowParam is the number of the first parameter after the window's.
func nextWindowParam(w plugincaps.SalesWindow) string {
	n := 6 + len(w.Scope)
	if strings.TrimSpace(w.RegisterID) != "" {
		n++
	}
	if strings.TrimSpace(w.WarehouseID) != "" {
		n++
	}
	return strconv.Itoa(n)
}

// windowQuery runs query (after the window's CTEs) and scans every row.
func (p *ReportingPort) windowQuery(ctx context.Context, w plugincaps.SalesWindow, name, query string, extra []any, scan func(pgx.Rows) error) error {
	cte, args, err := windowCTE(w)
	if err != nil {
		return err
	}
	if p == nil || p.pool == nil {
		return nil
	}
	// The window's parameters come first; extra ones are numbered after them.
	args = append(args, extra...)
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, cte+query, args...)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.reporting."+name+"_query_failed", "sales.repository.ReportingPort", name, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.reporting."+name+"_scan_failed", "sales.repository.ReportingPort", name, err)
		}
	}
	if err := rows.Err(); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.reporting."+name+"_rows_err", "sales.repository.ReportingPort", name, err)
	}
	return nil
}

// DailyRevenue implements plugincaps.SalesReportingPort.
func (p *ReportingPort) DailyRevenue(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesDayRevenue, error) {
	out := []plugincaps.SalesDayRevenue{}
	err := p.windowQuery(ctx, w, "daily_revenue", `
		SELECT to_char(day, 'YYYY-MM-DD'),
			COALESCE(SUM(sales), 0), COALESCE(SUM(returns), 0), COALESCE(SUM(txns), 0), COALESCE(SUM(return_count), 0)
		FROM (
			SELECT day, gross AS sales, 0 AS returns, 1 AS txns, 0 AS return_count FROM s
			UNION ALL
			SELECT day, 0, refunded, 0, 1 FROM r
		) x
		GROUP BY day
		ORDER BY day
	`, nil, func(rows pgx.Rows) error {
		var d plugincaps.SalesDayRevenue
		if err := rows.Scan(&d.Date, &d.Sales, &d.Returns, &d.Transactions, &d.ReturnCount); err != nil {
			return err
		}
		d.Net = d.Sales - d.Returns
		out = append(out, d)
		return nil
	})
	return out, err
}

// HourlyRevenue implements plugincaps.SalesReportingPort.
func (p *ReportingPort) HourlyRevenue(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesHourRevenue, error) {
	out := []plugincaps.SalesHourRevenue{}
	err := p.windowQuery(ctx, w, "hourly_revenue", `
		SELECT to_char(hr, 'YYYY-MM-DD HH24:00'),
			to_char(hr, 'YYYY-MM-DD'),
			EXTRACT(HOUR FROM hr)::int,
			COALESCE(SUM(sales), 0), COALESCE(SUM(returns), 0), COALESCE(SUM(txns), 0), COALESCE(SUM(return_count), 0)
		FROM (
			SELECT date_trunc('hour', local_ts) AS hr, gross AS sales, 0 AS returns, 1 AS txns, 0 AS return_count FROM s
			UNION ALL
			SELECT date_trunc('hour', local_ts) AS hr, 0, refunded, 0, 1 FROM r
		) x
		GROUP BY hr
		ORDER BY hr
	`, nil, func(rows pgx.Rows) error {
		var h plugincaps.SalesHourRevenue
		if err := rows.Scan(&h.Hour, &h.Date, &h.HourOfDay, &h.Sales, &h.Returns, &h.Transactions, &h.ReturnCount); err != nil {
			return err
		}
		h.Net = h.Sales - h.Returns
		out = append(out, h)
		return nil
	})
	return out, err
}

// WeeklyRevenue implements plugincaps.SalesReportingPort.
func (p *ReportingPort) WeeklyRevenue(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.SalesWeekRevenue, error) {
	out := []plugincaps.SalesWeekRevenue{}
	err := p.windowQuery(ctx, w, "weekly_revenue", `
		SELECT to_char(wk, 'YYYY-MM-DD'),
			COALESCE(SUM(sales), 0), COALESCE(SUM(returns), 0), COALESCE(SUM(txns), 0), COALESCE(SUM(return_count), 0)
		FROM (
			SELECT date_trunc('week', local_ts)::date AS wk, gross AS sales, 0 AS returns, 1 AS txns, 0 AS return_count FROM s
			UNION ALL
			SELECT date_trunc('week', local_ts)::date AS wk, 0, refunded, 0, 1 FROM r
		) x
		GROUP BY wk
		ORDER BY wk
	`, nil, func(rows pgx.Rows) error {
		var wk plugincaps.SalesWeekRevenue
		if err := rows.Scan(&wk.WeekStart, &wk.Sales, &wk.Returns, &wk.Transactions, &wk.ReturnCount); err != nil {
			return err
		}
		wk.Net = wk.Sales - wk.Returns
		out = append(out, wk)
		return nil
	})
	return out, err
}

// RevenueByLocation implements plugincaps.SalesReportingPort.
func (p *ReportingPort) RevenueByLocation(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.LocationRevenue, error) {
	out := []plugincaps.LocationRevenue{}
	err := p.windowQuery(ctx, w, "location_revenue", `
		SELECT COALESCE(reg.warehouse_id, ''),
			COALESCE(MAX(NULLIF(reg.location, '')), ''),
			COALESCE(SUM(x.sales), 0), COALESCE(SUM(x.returns), 0), COALESCE(SUM(x.txns), 0)
		FROM (
			SELECT register_id, gross AS sales, 0 AS returns, 1 AS txns FROM s
			UNION ALL
			SELECT register_id, 0, refunded, 0 FROM r
		) x
		LEFT JOIN registers reg ON reg.id = x.register_id AND reg.tenant_id = $1
		GROUP BY COALESCE(reg.warehouse_id, '')
		ORDER BY SUM(x.sales) - SUM(x.returns) DESC, COALESCE(reg.warehouse_id, '')
	`, nil, func(rows pgx.Rows) error {
		var loc plugincaps.LocationRevenue
		if err := rows.Scan(&loc.WarehouseID, &loc.WarehouseName, &loc.Sales, &loc.Returns, &loc.Transactions); err != nil {
			return err
		}
		loc.Net = loc.Sales - loc.Returns
		out = append(out, loc)
		return nil
	})
	return out, err
}

// RevenueByRegister implements plugincaps.SalesReportingPort.
func (p *ReportingPort) RevenueByRegister(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.RegisterRevenue, error) {
	out := []plugincaps.RegisterRevenue{}
	err := p.windowQuery(ctx, w, "register_revenue", `
		SELECT x.register_id,
			COALESCE(MAX(reg.name), 'Back office / Direct'),
			COALESCE(MAX(reg.warehouse_id), ''),
			COALESCE(MAX(NULLIF(reg.location, '')), ''),
			COALESCE(SUM(x.sales), 0), COALESCE(SUM(x.returns), 0), COALESCE(SUM(x.txns), 0)
		FROM (
			SELECT register_id, gross AS sales, 0 AS returns, 1 AS txns FROM s
			UNION ALL
			SELECT register_id, 0, refunded, 0 FROM r
		) x
		LEFT JOIN registers reg ON reg.id = x.register_id AND reg.tenant_id = $1
		GROUP BY x.register_id
		ORDER BY SUM(x.sales) - SUM(x.returns) DESC, x.register_id
	`, nil, func(rows pgx.Rows) error {
		var r plugincaps.RegisterRevenue
		if err := rows.Scan(&r.RegisterID, &r.RegisterName, &r.WarehouseID, &r.WarehouseName, &r.Sales, &r.Returns, &r.Transactions); err != nil {
			return err
		}
		r.Net = r.Sales - r.Returns
		out = append(out, r)
		return nil
	})
	return out, err
}

// RevenueByCashier implements plugincaps.SalesReportingPort.
func (p *ReportingPort) RevenueByCashier(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.CashierRevenue, error) {
	out := []plugincaps.CashierRevenue{}
	err := p.windowQuery(ctx, w, "cashier_revenue", `
		SELECT cashier_id, COALESCE(MAX(NULLIF(cashier_name, '')), ''),
			COALESCE(SUM(sales), 0), COALESCE(SUM(returns), 0), COALESCE(SUM(txns), 0)
		FROM (
			SELECT cashier_id, cashier_name, gross AS sales, 0 AS returns, 1 AS txns FROM s
			UNION ALL
			SELECT cashier_id, cashier_name, 0, refunded, 0 FROM r
		) x
		GROUP BY cashier_id
		ORDER BY SUM(sales) - SUM(returns) DESC, cashier_id
	`, nil, func(rows pgx.Rows) error {
		var c plugincaps.CashierRevenue
		if err := rows.Scan(&c.CashierID, &c.CashierName, &c.Sales, &c.Returns, &c.Transactions); err != nil {
			return err
		}
		c.Net = c.Sales - c.Returns
		out = append(out, c)
		return nil
	})
	return out, err
}

// productLinesSQL is every sold line (quantity and net amount before tax) and
// every returned line negated, with its product.
const productLinesSQL = `
	SELECT si.product_id, si.item_name AS name, COALESCE(si.quantity, 0) AS quantity, COALESCE(si.line_total, 0) AS revenue
	FROM sale_items si
	JOIN s ON s.id = si.sale_id
	WHERE si.tenant_id = $1 AND si.deleted_at IS NULL AND si.product_id IS NOT NULL
	UNION ALL
	SELECT li->>'product_id', li->>'product_name',
		-COALESCE((li->>'quantity_returned')::numeric, 0), -COALESCE((li->>'subtotal')::numeric, 0)
	FROM r CROSS JOIN LATERAL jsonb_array_elements(r.items) li
	WHERE COALESCE(li->>'product_id', '') <> ''`

// RevenueByProduct implements plugincaps.SalesReportingPort. The product's
// name, SKU and category come from the catalog tables of the same suite, read
// once per product rather than per line.
func (p *ReportingPort) RevenueByProduct(ctx context.Context, w plugincaps.SalesWindow, limit int) ([]plugincaps.ProductRevenue, error) {
	if limit <= 0 {
		limit = 10
	}
	out := []plugincaps.ProductRevenue{}
	err := p.windowQuery(ctx, w, "product_revenue", `
		SELECT x.product_id, COALESCE(p.name, x.name, ''), COALESCE(p.sku, ''),
			COALESCE(c.name, ''), x.quantity, x.revenue
		FROM (
			SELECT product_id, MAX(name) AS name, SUM(quantity) AS quantity, SUM(revenue) AS revenue
			FROM (`+productLinesSQL+`) lines
			GROUP BY product_id
			HAVING SUM(quantity) <> 0 OR SUM(revenue) <> 0
			ORDER BY SUM(revenue) DESC, SUM(quantity) DESC, product_id
			LIMIT $`+nextWindowParam(w)+`
		) x
		LEFT JOIN products p ON p.id = x.product_id AND p.tenant_id = $1
		LEFT JOIN categories c ON c.id = p.category_id AND c.tenant_id = $1
		ORDER BY x.revenue DESC, x.quantity DESC, x.product_id
	`, []any{limit}, func(rows pgx.Rows) error {
		var pr plugincaps.ProductRevenue
		if err := rows.Scan(&pr.ProductID, &pr.Name, &pr.SKU, &pr.Category, &pr.Quantity, &pr.Revenue); err != nil {
			return err
		}
		out = append(out, pr)
		return nil
	})
	return out, err
}

// RevenueByCategory implements plugincaps.SalesReportingPort.
func (p *ReportingPort) RevenueByCategory(ctx context.Context, w plugincaps.SalesWindow) ([]plugincaps.CategoryRevenue, error) {
	out := []plugincaps.CategoryRevenue{}
	err := p.windowQuery(ctx, w, "category_revenue", `
		SELECT COALESCE(c.id, ''), COALESCE(MAX(c.name), ''), SUM(x.quantity), SUM(x.revenue)
		FROM (
			SELECT product_id, SUM(quantity) AS quantity, SUM(revenue) AS revenue
			FROM (`+productLinesSQL+`) lines
			GROUP BY product_id
		) x
		LEFT JOIN products p ON p.id = x.product_id AND p.tenant_id = $1
		LEFT JOIN categories c ON c.id = p.category_id AND c.tenant_id = $1
		GROUP BY COALESCE(c.id, '')
		ORDER BY SUM(x.revenue) DESC
	`, nil, func(rows pgx.Rows) error {
		var c plugincaps.CategoryRevenue
		if err := rows.Scan(&c.CategoryID, &c.Name, &c.Quantity, &c.Revenue); err != nil {
			return err
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

// WindowTotals implements plugincaps.SalesReportingPort.
func (p *ReportingPort) WindowTotals(ctx context.Context, w plugincaps.SalesWindow) (plugincaps.SalesWindowTotals, error) {
	var out plugincaps.SalesWindowTotals
	err := p.windowQuery(ctx, w, "sales_totals", `
		SELECT (SELECT COUNT(*) FROM s),
			(SELECT COALESCE(SUM(gross), 0) FROM s)::float8,
			(SELECT COUNT(*) FROM r),
			(SELECT COALESCE(SUM(refunded), 0) FROM r)::float8
	`, nil, func(rows pgx.Rows) error {
		return rows.Scan(&out.Count, &out.Total, &out.ReturnCount, &out.Returns)
	})
	out.Net = out.Total - out.Returns
	return out, err
}

// RevenueBySaleField implements plugincaps.SalesReportingPort.
func (p *ReportingPort) RevenueBySaleField(ctx context.Context, w plugincaps.SalesWindow, field string, limit int) ([]plugincaps.SaleFieldRevenue, error) {
	out := []plugincaps.SaleFieldRevenue{}
	column := "sales." + pgx.Identifier{field}.Sanitize()
	err := p.windowQuery(ctx, w, "revenue_by_sale_field", `
		SELECT key, SUM(txns)::bigint, SUM(net)::float8
		FROM (
			SELECT to_jsonb(`+column+`) AS key, 1 AS txns, s.gross AS net
			FROM s JOIN sales ON sales.id = s.id AND sales.tenant_id = $1
			UNION ALL
			SELECT to_jsonb(`+column+`), 0, -r.refunded
			FROM r JOIN sales ON sales.id = r.sale_id AND sales.tenant_id = $1
		) x
		GROUP BY key
		ORDER BY key
		LIMIT $`+nextWindowParam(w), []any{limit}, func(rows pgx.Rows) error {
		var g plugincaps.SaleFieldRevenue
		if err := rows.Scan(&g.Key, &g.Transactions, &g.Net); err != nil {
			return err
		}
		out = append(out, g)
		return nil
	})
	return out, err
}

// PurchasesByCustomer implements plugincaps.SalesReportingPort. A customer's
// refunds come off whatever they spent in the window, whichever sale the
// return was for.
func (p *ReportingPort) PurchasesByCustomer(ctx context.Context, w plugincaps.SalesWindow, limit int) ([]plugincaps.CustomerPurchases, error) {
	out := []plugincaps.CustomerPurchases{}
	if limit <= 0 {
		return out, nil
	}
	err := p.windowQuery(ctx, w, "purchases_by_customer", `
		SELECT bought.customer_id, bought.orders,
			(bought.gross - COALESCE(refunds.refunded, 0))::float8 AS spent,
			bought.first_day, bought.last_day
		FROM (
			SELECT customer_id, COUNT(*) AS orders, SUM(gross) AS gross, MIN(day) AS first_day, MAX(day) AS last_day
			FROM s WHERE customer_id <> '' GROUP BY customer_id
		) bought
		LEFT JOIN (
			SELECT customer_id, SUM(refunded) AS refunded FROM r WHERE customer_id <> '' GROUP BY customer_id
		) refunds ON refunds.customer_id = bought.customer_id
		ORDER BY spent DESC, bought.customer_id
		LIMIT $`+nextWindowParam(w), []any{limit}, func(rows pgx.Rows) error {
		var c plugincaps.CustomerPurchases
		if err := rows.Scan(&c.CustomerID, &c.Orders, &c.Spent, &c.First, &c.Last); err != nil {
			return err
		}
		c.First = time.Date(c.First.Year(), c.First.Month(), c.First.Day(), 0, 0, 0, 0, time.UTC)
		c.Last = time.Date(c.Last.Year(), c.Last.Month(), c.Last.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, c)
		return nil
	})
	return out, err
}

// WindowDocumentIDs implements plugincaps.SalesReportingPort.
func (p *ReportingPort) WindowDocumentIDs(ctx context.Context, w plugincaps.SalesWindow) ([]string, []string, error) {
	saleIDs, returnIDs := []string{}, []string{}
	err := p.windowQuery(ctx, w, "window_documents", `
		SELECT kind, id FROM (
			SELECT 'sale' AS kind, id FROM s
			UNION ALL
			SELECT 'return' AS kind, id FROM r
		) docs`, nil, func(rows pgx.Rows) error {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return err
		}
		if kind == "sale" {
			saleIDs = append(saleIDs, id)
		} else {
			returnIDs = append(returnIDs, id)
		}
		return nil
	})
	return saleIDs, returnIDs, err
}

// RecentSales implements plugincaps.SalesReportingPort. Each source hands
// over only its own newest rows, read from an index in date order: sales by
// sale_date and the few sales without one by created_at.
func (p *ReportingPort) RecentSales(ctx context.Context, tenantID, companyID string, scope plugincaps.RowScope, limit int) ([]plugincaps.RecentDocument, error) {
	out := []plugincaps.RecentDocument{}
	if limit <= 0 {
		limit = 10
	}
	scopeSQL, scopeArgs, err := scope.SQLPredicates("s", 4)
	if err != nil {
		return out, err
	}
	if p == nil || p.pool == nil {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT id, number, at, customer, total, status FROM (
			(SELECT s.id,
				COALESCE(NULLIF(s.invoice_number, ''), NULLIF(s.sale_number, ''), '') AS number,
				s.sale_date AS at,
				COALESCE(s.customer_name, '') AS customer,
				COALESCE(s.total, 0)::float8 AS total,
				COALESCE(s.status, '') AS status
			FROM sales s
			WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.deleted_at IS NULL
				AND s.sale_date IS NOT NULL
				AND LOWER(COALESCE(s.status, '')) NOT IN ('draft', 'on_hold')`+scopeSQL+`
			ORDER BY s.sale_date DESC
			LIMIT $3)
			UNION ALL
			(SELECT s.id,
				COALESCE(NULLIF(s.invoice_number, ''), NULLIF(s.sale_number, ''), ''),
				s.created_at,
				COALESCE(s.customer_name, ''),
				COALESCE(s.total, 0)::float8,
				COALESCE(s.status, '')
			FROM sales s
			WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.deleted_at IS NULL
				AND s.sale_date IS NULL
				AND LOWER(COALESCE(s.status, '')) NOT IN ('draft', 'on_hold')`+scopeSQL+`
			ORDER BY s.created_at DESC
			LIMIT $3)
		) x
		ORDER BY at DESC
		LIMIT $3
	`, append([]any{tenantID, companyID, limit}, scopeArgs...)...)
	if err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "sales.reporting.recent_sales_failed", "sales.repository.ReportingPort.RecentSales", "query", err)
	}
	defer rows.Close()
	for rows.Next() {
		a := plugincaps.RecentDocument{Kind: "sale"}
		var at time.Time
		if err := rows.Scan(&a.ID, &a.Number, &at, &a.Customer, &a.Total, &a.Status); err != nil {
			return out, logging.LogInfraErrorAndReturn(ctx, "sales.reporting.recent_sales_scan_failed", "sales.repository.ReportingPort.RecentSales", "scan", err)
		}
		a.Date = at
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return out, logging.LogInfraErrorAndReturn(ctx, "sales.reporting.recent_sales_rows_err", "sales.repository.ReportingPort.RecentSales", "rows_err", err)
	}
	return out, nil
}

// ReturnNumbers implements plugincaps.SalesReportingPort.
func (p *ReportingPort) ReturnNumbers(ctx context.Context, tenantID string, returnIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(returnIDs))
	if len(returnIDs) == 0 || p == nil || p.pool == nil {
		return out, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT r.id::text, COALESCE(r.return_number, '')
		FROM returns r
		WHERE r.tenant_id = $1::uuid AND r.id::text = ANY($2::text[])`, tenantID, returnIDs)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.reporting.return_numbers_failed", "sales.repository.ReportingPort.ReturnNumbers", "query", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, number string
		if err := rows.Scan(&id, &number); err != nil {
			return nil, err
		}
		out[id] = number
	}
	return out, rows.Err()
}
