package service

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// salesAnalyticsMaxDaysHourly caps hourly reports to 31 days (744 hourly buckets).
	salesAnalyticsMaxDaysHourly = 31
	// salesAnalyticsMaxDays caps daily reports to 366 days.
	salesAnalyticsMaxDays = 366
	// salesAnalyticsMaxDaysWeekly allows multi-year (5-year) weekly historical reports.
	salesAnalyticsMaxDaysWeekly = 1826
)

type extendedSalesMetrics interface {
	HourlyRevenue(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.HourlyRevenue, error)
	WeeklyRevenue(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.WeeklyRevenue, error)
	RevenueByLocation(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.LocationRevenue, error)
	RevenueByRegister(ctx context.Context, w dashboardrepo.SalesWindow) ([]types.RegisterRevenue, error)
	SalesWindowTotals(ctx context.Context, w dashboardrepo.SalesWindow) (plugincaps.SalesWindowTotals, error)
}

func normalizeGranularity(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "daily":
		return "daily", nil
	case "hourly":
		return "hourly", nil
	case "weekly":
		return "weekly", nil
	default:
		return "", apperr.Validation("granularity must be hourly, daily, or weekly")
	}
}

func pctDelta(current, previous float64) *float64 {
	if previous == 0 {
		return nil
	}
	v := ((current - previous) / previous) * 100
	return &v
}

// GetSalesAnalytics is the reports hub over whole company calendar days:
// every sale and return in the window (no sample), by hour/day/week, location,
// register, tender, cashier, product and category. "Own records" callers get
// their own sales and the returns of them.
func (s *DefaultService) GetSalesAnalytics(ctx context.Context, req types.SalesAnalyticsRequest) (types.SalesAnalyticsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSalesAnalytics")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetSalesAnalytics")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.SalesAnalyticsResponse{}, err
	}
	if resolved.CompanyID == "" {
		return types.SalesAnalyticsResponse{}, apperr.Forbidden("sales analytics require company scope")
	}
	if err := requireSalesView(ctx, s.auth); err != nil {
		return types.SalesAnalyticsResponse{}, err
	}
	scope, ok := sqlRowScope(saleRowScope(ctx, s.auth, resolved.CompanyID))
	if !ok {
		return types.SalesAnalyticsResponse{}, apperr.Forbidden("sales analytics cannot be narrowed to your data scope")
	}
	granularity, err := normalizeGranularity(req.Granularity)
	if err != nil {
		return types.SalesAnalyticsResponse{}, err
	}
	tz := s.companyTimezone(ctx, resolved.CompanyID)
	loc := validitywindow.Location(tz)
	from, to, err := analyticsDays(req, time.Now().In(loc), loc)
	if err != nil {
		return types.SalesAnalyticsResponse{}, err
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	registerID := strings.TrimSpace(req.RegisterID)
	window := dashboardrepo.SalesWindow{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		Start: from, End: to.AddDate(0, 0, 1), TZ: tz, Scope: scope,
		WarehouseID: warehouseID, RegisterID: registerID,
	}
	limit := req.ProductLimit
	if limit <= 0 || limit > 200 {
		limit = 20
	}

	out := types.SalesAnalyticsResponse{
		DateFrom: from.Format(time.DateOnly), DateTo: to.Format(time.DateOnly),
		Timezone: tz, Granularity: granularity,
		WarehouseID: warehouseID, RegisterID: registerID,
	}
	ext, hasExt := s.metrics.(extendedSalesMetrics)

	var prevTotals plugincaps.SalesWindowTotals
	var prevFrom, prevTo time.Time
	if req.ComparePrevious && hasExt {
		// Midnights are 23 or 25 hours apart where the clocks change.
		spanDays := int(math.Round(to.Sub(from).Hours()/24)) + 1
		prevTo = from.AddDate(0, 0, -1)
		prevFrom = from.AddDate(0, 0, -spanDays)
	}

	g, _ := safe.NewErrGroup(ctx)
	switch granularity {
	case "hourly":
		if hasExt {
			g.Go("dashboard.sales.hourly", func(gctx context.Context) (err error) { out.Hourly, err = ext.HourlyRevenue(gctx, window); return err })
		}
		g.Go("dashboard.sales.daily", func(gctx context.Context) (err error) {
			out.Daily, err = s.metrics.DailyRevenue(gctx, window)
			return err
		})
	case "weekly":
		if hasExt {
			g.Go("dashboard.sales.weekly", func(gctx context.Context) (err error) { out.Weekly, err = ext.WeeklyRevenue(gctx, window); return err })
		}
		if to.Sub(from) < salesAnalyticsMaxDays*24*time.Hour {
			g.Go("dashboard.sales.daily", func(gctx context.Context) (err error) {
				out.Daily, err = s.metrics.DailyRevenue(gctx, window)
				return err
			})
		}
	default:
		g.Go("dashboard.sales.daily", func(gctx context.Context) (err error) {
			out.Daily, err = s.metrics.DailyRevenue(gctx, window)
			return err
		})
	}
	if hasExt {
		g.Go("dashboard.sales.by_location", func(gctx context.Context) (err error) {
			out.ByLocation, err = ext.RevenueByLocation(gctx, window)
			return err
		})
		g.Go("dashboard.sales.by_register", func(gctx context.Context) (err error) {
			out.ByRegister, err = ext.RevenueByRegister(gctx, window)
			return err
		})
	}
	g.Go("dashboard.sales.by_tender", func(gctx context.Context) (err error) {
		out.ByTender, err = s.metrics.RevenueByTender(gctx, window)
		return err
	})
	g.Go("dashboard.sales.by_cashier", func(gctx context.Context) (err error) {
		out.ByCashier, err = s.metrics.RevenueByCashier(gctx, window)
		return err
	})
	g.Go("dashboard.sales.by_product", func(gctx context.Context) (err error) {
		out.ByProduct, err = s.metrics.RevenueByProduct(gctx, window, limit)
		return err
	})
	g.Go("dashboard.sales.by_category", func(gctx context.Context) (err error) {
		out.ByCategory, err = s.metrics.RevenueByCategory(gctx, window)
		return err
	})
	if req.ComparePrevious && hasExt {
		prevWin := window
		prevWin.Start = prevFrom
		prevWin.End = prevTo.AddDate(0, 0, 1)
		g.Go("dashboard.sales.prev_totals", func(gctx context.Context) (err error) {
			prevTotals, err = ext.SalesWindowTotals(gctx, prevWin)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return types.SalesAnalyticsResponse{}, logging.LogInfraErrorAndReturn(ctx, "dashboard.sales_analytics.failed", "dashboard.service", "get_sales_analytics", err)
	}

	if granularity == "weekly" && len(out.Daily) == 0 && len(out.Weekly) > 0 {
		for _, wk := range out.Weekly {
			out.Sales += wk.Sales
			out.Returns += wk.Returns
			out.Transactions += wk.Transactions
		}
	} else {
		for _, d := range out.Daily {
			out.Sales += d.Sales
			out.Returns += d.Returns
			out.Transactions += d.Transactions
		}
	}
	out.Net = out.Sales - out.Returns
	if out.Transactions > 0 {
		out.AverageSale = out.Sales / float64(out.Transactions)
	}
	if req.ComparePrevious && hasExt {
		var prevAvg float64
		if prevTotals.Count > 0 {
			prevAvg = prevTotals.Total / float64(prevTotals.Count)
		}
		out.PreviousPeriod = &types.SalesPeriodComparison{
			DateFrom:             prevFrom.Format(time.DateOnly),
			DateTo:               prevTo.Format(time.DateOnly),
			Sales:                prevTotals.Total,
			Returns:              prevTotals.Returns,
			Net:                  prevTotals.Net,
			Transactions:         prevTotals.Count,
			AverageSale:          prevAvg,
			NetDeltaPct:          pctDelta(out.Net, prevTotals.Net),
			SalesDeltaPct:        pctDelta(out.Sales, prevTotals.Total),
			TransactionsDeltaPct: pctDelta(float64(out.Transactions), float64(prevTotals.Count)),
		}
	}
	if len(out.ByLocation) > 0 || len(out.ByRegister) > 0 {
		s.enrichLocationNames(ctx, resolved.TenantID, resolved.CompanyID, out.ByLocation, out.ByRegister)
	}
	return out, nil
}

func (s *DefaultService) enrichLocationNames(
	ctx context.Context,
	tenantID, companyID string,
	locations []types.LocationRevenue,
	registers []types.RegisterRevenue,
) {
	if s.repo == nil {
		return
	}
	rows, err := s.repo.ListData(ctx, "Warehouse", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
	}, 200, 0)
	if err != nil {
		return
	}
	names := make(map[string]string, len(rows))
	for _, r := range rows {
		id, _ := r["id"].(string)
		name, _ := r["name"].(string)
		if id != "" && strings.TrimSpace(name) != "" {
			names[id] = strings.TrimSpace(name)
		}
	}
	for i := range locations {
		if n := names[locations[i].WarehouseID]; n != "" {
			locations[i].WarehouseName = n
		} else if locations[i].WarehouseName == "" {
			if locations[i].WarehouseID == "" {
				locations[i].WarehouseName = "Back office / Direct"
			} else {
				locations[i].WarehouseName = locations[i].WarehouseID
			}
		}
	}
	for i := range registers {
		if n := names[registers[i].WarehouseID]; n != "" {
			registers[i].WarehouseName = n
		}
	}
}

// analyticsDays is the window's first and last day (midnight in loc): the
// last 30 days to today when the request names none (or today for hourly).
func analyticsDays(req types.SalesAnalyticsRequest, now time.Time, loc *time.Location) (from, to time.Time, err error) {
	granularity, err := normalizeGranularity(req.Granularity)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	day := func(raw string, fallback time.Time) (time.Time, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return time.Date(fallback.Year(), fallback.Month(), fallback.Day(), 0, 0, 0, 0, loc), nil
		}
		d, err := time.ParseInLocation(time.DateOnly, raw, loc)
		if err != nil {
			return time.Time{}, apperr.Validation("dates must be YYYY-MM-DD")
		}
		return d, nil
	}
	if to, err = day(req.DateTo, now); err != nil {
		return
	}
	defaultSpan := -29
	if granularity == "hourly" {
		defaultSpan = 0
	} else if granularity == "weekly" {
		defaultSpan = -83 // 12 weeks
	}
	if from, err = day(req.DateFrom, to.AddDate(0, 0, defaultSpan)); err != nil {
		return
	}
	if from.After(to) {
		return from, to, apperr.Validation("date_from must not be after date_to")
	}
	maxDays := salesAnalyticsMaxDays
	switch granularity {
	case "hourly":
		maxDays = salesAnalyticsMaxDaysHourly
	case "weekly":
		maxDays = salesAnalyticsMaxDaysWeekly
	}
	if to.Sub(from) >= time.Duration(maxDays)*24*time.Hour {
		article := "a"
		if granularity == "hourly" {
			article = "an"
		}
		return from, to, apperr.Validation(article + " " + granularity + " sales analytics window is at most " + strconv.Itoa(maxDays) + " days")
	}
	return from, to, nil
}
