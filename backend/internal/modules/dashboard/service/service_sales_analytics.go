package service

import (
	"context"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// salesAnalyticsMaxDays caps a reports window.
const salesAnalyticsMaxDays = 366

// GetSalesAnalytics is the reports hub over whole company calendar days:
// every sale and return in the window (no sample), by day, tender, cashier,
// product and category. "Own records" callers get their own sales and the
// returns of them.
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
	tz := s.companyTimezone(ctx, resolved.CompanyID)
	loc := validitywindow.Location(tz)
	from, to, err := analyticsDays(req, time.Now().In(loc), loc)
	if err != nil {
		return types.SalesAnalyticsResponse{}, err
	}
	window := dashboardrepo.SalesWindow{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID,
		Start: from, End: to.AddDate(0, 0, 1), TZ: tz, Scope: scope,
	}
	limit := req.ProductLimit
	if limit <= 0 || limit > 200 {
		limit = 20
	}

	out := types.SalesAnalyticsResponse{
		DateFrom: from.Format(time.DateOnly), DateTo: to.Format(time.DateOnly), Timezone: tz,
	}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { out.Daily, err = s.metrics.DailyRevenue(gctx, window); return err })
	g.Go(func() (err error) { out.ByTender, err = s.metrics.RevenueByTender(gctx, window); return err })
	g.Go(func() (err error) { out.ByCashier, err = s.metrics.RevenueByCashier(gctx, window); return err })
	g.Go(func() (err error) { out.ByProduct, err = s.metrics.RevenueByProduct(gctx, window, limit); return err })
	g.Go(func() (err error) { out.ByCategory, err = s.metrics.RevenueByCategory(gctx, window); return err })
	if err := g.Wait(); err != nil {
		return types.SalesAnalyticsResponse{}, logging.LogInfraErrorAndReturn(ctx, "dashboard.sales_analytics.failed", "dashboard.service", "get_sales_analytics", err)
	}
	for _, d := range out.Daily {
		out.Sales += d.Sales
		out.Returns += d.Returns
		out.Transactions += d.Transactions
	}
	out.Net = out.Sales - out.Returns
	if out.Transactions > 0 {
		out.AverageSale = out.Sales / float64(out.Transactions)
	}
	return out, nil
}

// analyticsDays is the window's first and last day (midnight in loc): the
// last 30 days to today when the request names none.
func analyticsDays(req types.SalesAnalyticsRequest, now time.Time, loc *time.Location) (from, to time.Time, err error) {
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
	if from, err = day(req.DateFrom, to.AddDate(0, 0, -29)); err != nil {
		return
	}
	if from.After(to) {
		return from, to, apperr.Validation("date_from must not be after date_to")
	}
	if to.Sub(from) >= salesAnalyticsMaxDays*24*time.Hour {
		return from, to, apperr.Validation("a sales analytics window is at most 366 days")
	}
	return from, to, nil
}
