package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/LinearBits/linear-bits/shared/safe"
)

func (s *DefaultService) GetDashboardData(ctx context.Context, req types.DashboardRequest) (types.DashboardDataResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetDashboardData")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetDashboardData")
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.DashboardDataResponse{}, err
	}
	// Each figure is narrowed by the caller's data scope for its entity
	// ("own records" roles see their own sales, invoices, ...). Narrowed
	// results are never cached, so the per-company cache and its
	// invalidation stay company-wide.
	var (
		productScope  = rowScope(ctx, s.auth, "Product", resolved.CompanyID)
		customerScope = rowScope(ctx, s.auth, "Customer", resolved.CompanyID)
		saleScope     = saleRowScope(ctx, s.auth, resolved.CompanyID)
		invoiceScope  = rowScope(ctx, s.auth, "Invoice", resolved.CompanyID)
		orderScope    = rowScope(ctx, s.auth, "SalesOrder", resolved.CompanyID)
		scoped        = productScope != nil || customerScope != nil || saleScope != nil || invoiceScope != nil || orderScope != nil
	)
	// A figure is read only by a caller who may view what it counts; the
	// others stay at zero or empty. A reduced answer is never cached.
	var (
		seeProducts  = canView(ctx, s.auth, "product")
		seeCustomers = canView(ctx, s.auth, "customer")
		seeSales     = canView(ctx, s.auth, "sale")
		seeInvoices  = canView(ctx, s.auth, "invoice")
		seeOrders    = canView(ctx, s.auth, "salesorder")
	)
	if !seeProducts || !seeCustomers || !seeSales || !seeInvoices || !seeOrders {
		scoped = true
	}
	tz := s.companyTimezone(ctx, resolved.CompanyID)
	start, end, _, _ := getPeriodRange(req.Period, validitywindow.Location(tz))
	calendar := dashboardWindow(start, end, tz)

	// --- Redis Caching Start ---
	var cacheKey string
	if s.rdb != nil && !scoped {
		cacheKey = fmt.Sprintf("dashboard:data:%s:%s:%s", resolved.TenantID, resolved.CompanyID, normalizeDashboardPeriod(req.Period))
		if val, err := s.rdb.Get(ctx, cacheKey).Result(); err == nil {
			var cachedData types.DashboardDataResponse
			if err := json.Unmarshal([]byte(val), &cachedData); err == nil && cachedData.Window == calendar {
				logging.InfraEvent(ctx, slog.LevelInfo, "dashboard.data.cache_hit", slog.String("cache_key", cacheKey))
				cachedData.RecentSales = s.readableSales(ctx, cachedData.RecentSales)
				return cachedData, nil
			}
		}
	}
	// --- Redis Caching End ---

	filters := map[string]any{"tenant_id": resolved.TenantID}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}

	// Run the independent counts/lists concurrently to cut first-paint latency
	// from the sum of ~7 serial DB round trips down to the slowest single query.
	var (
		productTotal, customerTotal, salesTotal, invoiceTotal int64
		pendingOrders                                         int64
		stockAlertCount                                       int64
		recentSales, stockAlerts                              []map[string]any
		topProducts                                           = []types.ProductRevenue{}
		salesByTender                                         = []types.TenderRevenue{}
	)
	saleFilters := withRowScope(filters, saleScope)
	saleSQL, saleSQLOK := sqlRowScope(saleScope)
	productSQL, productSQLOK := sqlRowScope(productScope)
	var window dashboardrepo.SalesWindow
	if resolved.CompanyID != "" && saleSQLOK && seeSales {
		window = dashboardrepo.SalesWindow{
			TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, Start: start, End: end, TZ: tz, Scope: saleSQL,
		}
	}
	g, _ := safe.NewErrGroup(ctx)
	// Every total counts the entity through the caller's row scope.
	recentSales = []map[string]any{}
	if seeProducts {
		g.Go("dashboard.data.products_count", func(gctx context.Context) (err error) {
			productTotal, err = countEntityTotal(gctx, s.repo, "Product", withRowScope(filters, productScope))
			return err
		})
	}
	if seeCustomers {
		g.Go("dashboard.data.customers_count", func(gctx context.Context) (err error) {
			customerTotal, err = countEntityTotal(gctx, s.repo, "Customer", withRowScope(filters, customerScope))
			return err
		})
	}
	if seeSales {
		g.Go("dashboard.data.sales_count", func(gctx context.Context) (err error) {
			salesTotal, err = countEntityTotal(gctx, s.repo, "Sale", saleFilters)
			return err
		})
		// The latest sales, newest first (an entity list is in id order). The
		// filters are cloned: the repository narrows the map it is given.
		g.Go("dashboard.data.recent_sales", func(gctx context.Context) (err error) {
			rows, err := s.repo.QueryEntityData(gctx, "Sale", plugincaps.QueryPageParams{
				Filters: maps.CloneAny(saleFilters), Sort: "-created_at", Limit: 5,
			})
			if rows != nil {
				recentSales = rows
			}
			return err
		})
	}
	if seeInvoices {
		g.Go("dashboard.data.invoices_count", func(gctx context.Context) (err error) {
			invoiceTotal, err = countEntityTotal(gctx, s.repo, "Invoice", withRowScope(filters, invoiceScope))
			return err
		})
	}
	// Sales orders not yet fulfilled or cancelled.
	if seeOrders {
		g.Go("dashboard.data.orders_count", func(gctx context.Context) (err error) {
			open := maps.CloneAny(filters)
			open["status"] = map[string]any{"$in": []any{"pending", "confirmed", "processing"}}
			pendingOrders, err = countEntityTotal(gctx, s.repo, "SalesOrder", withRowScope(open, orderScope))
			return err
		})
	}
	// The period's best sellers net of returns, and its takings per payment
	// method. A scope SQL cannot express leaves both empty rather than
	// showing figures outside it.
	if window.CompanyID != "" {
		g.Go("dashboard.data.top_products", func(gctx context.Context) (err error) {
			topProducts, err = s.metrics.RevenueByProduct(gctx, window, 5)
			return err
		})
		g.Go("dashboard.data.sales_by_tender", func(gctx context.Context) (err error) {
			salesByTender, err = s.metrics.RevenueByTender(gctx, window)
			return err
		})
	}
	// Products at or below their reorder threshold: the count and a sample.
	g.Go("dashboard.data.stock_alerts", func(gctx context.Context) (err error) {
		stockAlerts = []map[string]any{}
		if !productSQLOK || !seeProducts {
			return nil
		}
		count, sample, err := s.metrics.LowStockCountAndSample(gctx, resolved.TenantID, resolved.CompanyID, 10, productSQL)
		if err != nil {
			return err
		}
		stockAlertCount = count
		if sample != nil {
			stockAlerts = sample
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return types.DashboardDataResponse{}, logging.LogInfraErrorAndReturn(
			ctx,
			"dashboard.data.query_failed",
			"dashboard.service",
			"get_data",
			err,
		)
	}

	data := types.DashboardDataResponse{
		Window: calendar,
		Availability: types.DashboardAvailability{
			Customers: seeCustomers, OpenOrders: seeOrders, LowStock: seeProducts && productSQLOK,
			RecentSales: seeSales, SalesBreakdown: window.CompanyID != "",
		},
		Metrics: map[string]any{
			"total_products":  productTotal,
			"total_customers": customerTotal,
			"total_sales":     salesTotal,
			"total_invoices":  invoiceTotal,
			"low_stock_count": stockAlertCount,
			"pending_orders":  pendingOrders,
			"generated_at":    time.Now(),
		},
		RecentSales:   recentSales,
		TopProducts:   topProducts,
		SalesByTender: salesByTender,
		StockAlerts:   stockAlerts,
	}

	// --- Redis Caching Save Start ---
	if s.rdb != nil && cacheKey != "" {
		if val, err := json.Marshal(data); err == nil {
			if setErr := s.rdb.Set(ctx, cacheKey, val, 5*time.Minute).Err(); setErr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.data.cache_save_failed",
					logging.ErrorAttr(setErr),
					slog.String("cache_key", cacheKey),
					slog.String(logging.FieldFailureLocation, "dashboard.service.GetDashboardData"),
					slog.String(logging.FieldFailureStep, "redis_set"),
				)
			} else {
				logging.InfraEvent(ctx, slog.LevelInfo, "dashboard.data.cache_saved", slog.String("cache_key", cacheKey))
			}
		}
	}
	// --- Redis Caching Save End ---

	data.RecentSales = s.readableSales(ctx, data.RecentSales)
	return data, nil
}

// readableSales are the latest sales without the fields the caller's role
// may not read, as the sale list shows them. The cache keeps whole rows: it
// is shared by company-wide callers whose field rules can differ.
func (s *DefaultService) readableSales(ctx context.Context, rows []map[string]any) []map[string]any {
	if s.auth == nil || len(rows) == 0 {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = s.auth.StripReadRestrictedFields(ctx, "Sale", row)
	}
	return out
}

func (s *DefaultService) GetDashboardSales(ctx context.Context, req types.DashboardRequest) (types.DashboardSalesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetDashboardSales")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetDashboardSales")
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.DashboardSalesResponse{}, err
	}
	filters := map[string]any{
		"tenant_id": resolved.TenantID,
		"status":    completedSaleStatusFilter(),
	}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	if err := requireSalesView(ctx, s.auth); err != nil {
		return types.DashboardSalesResponse{}, err
	}
	// "Own records" callers see revenue from their own sales only.
	saleScope := saleRowScope(ctx, s.auth, resolved.CompanyID)
	sqlScope, sqlScopeOK := sqlRowScope(saleScope)
	useSQL := resolved.CompanyID != "" && sqlScopeOK
	filters = withRowScope(filters, saleScope)

	tz := s.companyTimezone(ctx, resolved.CompanyID)
	periodFilters := maps.CloneAny(filters)
	currentStart, currentEnd, prevStart, prevEnd := getPeriodRange(req.Period, validitywindow.Location(tz))
	periodFilters["created_at"] = map[string]any{"$gte": currentStart, "$lt": currentEnd}
	prevFilters := maps.CloneAny(filters)
	prevFilters["created_at"] = map[string]any{"$gte": prevStart, "$lt": prevEnd}

	var priorTotal, priorGross float64
	var priorCount int64
	var priorErr error
	if useSQL {
		priorTotal, priorGross, priorCount, priorErr = s.periodNetRevenue(ctx, resolved.TenantID, resolved.CompanyID, prevStart, prevEnd, tz, sqlScope)
	} else {
		priorTotal, priorErr = s.repo.Sum(ctx, "Sale", "total", prevFilters)
	}
	if priorErr != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.sales.previous_period_failed",
			logging.ErrorAttr(priorErr),
			slog.String(logging.FieldFailureLocation, "dashboard.service.get_sales.prev"),
		)
		priorTotal = 0
	}

	salesGrowth := func(current, prior float64) float64 {
		if prior > 0 {
			return ((current - prior) / prior) * 100
		}
		if current > 0 {
			return 100
		}
		return 0
	}

	if useSQL {
		dailySales, err := s.metrics.DailyRevenue(ctx, dashboardrepo.SalesWindow{
			TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, Start: currentStart, End: currentEnd, TZ: tz, Scope: sqlScope,
		})
		if err != nil {
			return types.DashboardSalesResponse{}, logging.LogInfraErrorAndReturn(
				ctx,
				"dashboard.sales.aggregate_failed",
				"dashboard.service",
				"get_sales",
				err,
			)
		}
		var totalSales, grossSales float64
		var transactions int64
		for _, d := range dailySales {
			totalSales += d.Net
			grossSales += d.Sales
			transactions += d.Transactions
		}
		var comparison *types.DashboardSalesComparison
		if priorErr == nil {
			comparison = &types.DashboardSalesComparison{
				GrossSales: grossSales, PriorGrossSales: priorGross,
				Transactions: transactions, PriorTransactions: priorCount,
			}
		}
		return types.DashboardSalesResponse{
			Window:           dashboardWindow(currentStart, currentEnd, tz),
			SeriesAvailable:  true,
			Comparison:       comparison,
			ComparisonFailed: priorErr != nil,
			DailySales:       dailySales,
			TotalSales:       totalSales,
			PriorTotalSales:  priorTotal,
			Growth:           salesGrowth(totalSales, priorTotal),
		}, nil
	}

	revenue, err := s.repo.Sum(ctx, "Sale", "total", periodFilters)
	if err != nil {
		return types.DashboardSalesResponse{}, logging.LogInfraErrorAndReturn(
			ctx,
			"dashboard.sales.sum_failed",
			"dashboard.service",
			"get_sales",
			err,
		)
	}

	// Without a company, or with a scope SQL cannot express, only the
	// period total is computed; there is no daily series.
	return types.DashboardSalesResponse{
		Window:           dashboardWindow(currentStart, currentEnd, tz),
		ComparisonFailed: priorErr != nil,
		DailySales:       []types.DailyRevenue{},
		TotalSales:       revenue,
		PriorTotalSales:  priorTotal,
		Growth:           salesGrowth(revenue, priorTotal),
	}, nil
}
