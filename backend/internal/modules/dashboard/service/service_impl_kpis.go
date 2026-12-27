package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) GetKPIMetrics(ctx context.Context, req types.DashboardRequest) (types.KPIMetricsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetKPIMetrics")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetKPIMetrics")
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.KPIMetricsResponse{}, err
	}
	// Before the cache: a cached figure is the company's.
	if err := requireSalesView(ctx, s.auth); err != nil {
		return types.KPIMetricsResponse{}, err
	}
	// A caller whose data scope narrows sales ("own records") gets figures
	// over their own sales only; those are never cached, so the per-company
	// cache and its invalidation stay company-wide.
	saleScope := saleRowScope(ctx, s.auth, resolved.CompanyID)
	sqlScope, sqlScopeOK := sqlRowScope(saleScope)
	useSQL := resolved.CompanyID != "" && sqlScopeOK
	tz := s.companyTimezone(ctx, resolved.CompanyID)
	currentStart, currentEnd, prevStart, prevEnd := getPeriodRange(req.Period, validitywindow.Location(tz))
	window := dashboardWindow(currentStart, currentEnd, tz)

	// --- Redis Caching Start ---
	var cacheKey string
	if s.rdb != nil && saleScope == nil {
		cacheKey = fmt.Sprintf("dashboard:kpi:%s:%s:%s", resolved.TenantID, resolved.CompanyID, normalizeDashboardPeriod(req.Period))
		if val, err := s.rdb.Get(ctx, cacheKey).Result(); err == nil {
			var cachedKPI types.KPIMetricsResponse
			if err := json.Unmarshal([]byte(val), &cachedKPI); err == nil && cachedKPI.Window == window {
				logging.InfraEvent(ctx, slog.LevelInfo, "dashboard.kpi.cache_hit", slog.String("cache_key", cacheKey))
				return cachedKPI, nil
			}
		}
	}
	// --- Redis Caching End ---

	sfKey := fmt.Sprintf("dashboard:kpi:%s:%s:%s", resolved.TenantID, resolved.CompanyID, normalizeDashboardPeriod(req.Period)) +
		":" + window.To + ":" + tz + scopeKey(saleScope)

	flight := s.kpiSF.DoChan(sfKey, func() (any, error) {
		// An abandoned dashboard view must not cancel figures still needed by another view.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		filters := map[string]any{
			"tenant_id": resolved.TenantID,
			"status":    completedSaleStatusFilter(),
		}
		if resolved.CompanyID != "" {
			filters["company_id"] = resolved.CompanyID
		}
		filters = withRowScope(filters, saleScope)

		// Run all three DB queries in parallel to cut latency from sum-of-waits to max-of-waits.
		currentFilters := maps.CloneAny(filters)
		currentFilters["created_at"] = map[string]any{"$gte": currentStart, "$lt": currentEnd}
		prevFilters := maps.CloneAny(filters)
		prevFilters["created_at"] = map[string]any{"$gte": prevStart, "$lt": prevEnd}

		var (
			salesCount  int64
			revenue     float64
			grossSales  float64 // sales before returns (the SQL path)
			prevRevenue float64
			countErr    error
			revenueErr  error
			prevRevErr  error
			wg          sync.WaitGroup
		)
		if useSQL {
			safe.GoWG(ctx, &wg, "erp.dashboard.kpi.current_revenue", func(ctx context.Context) {
				revenue, grossSales, salesCount, revenueErr = s.periodNetRevenue(ctx, resolved.TenantID, resolved.CompanyID, currentStart, currentEnd, tz, sqlScope)
				countErr = revenueErr
			})
			safe.GoWG(ctx, &wg, "erp.dashboard.kpi.prev_revenue", func(ctx context.Context) {
				prevRevenue, _, _, prevRevErr = s.periodNetRevenue(ctx, resolved.TenantID, resolved.CompanyID, prevStart, prevEnd, tz, sqlScope)
				if prevRevErr != nil {
					logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.kpi.previous_period_revenue_failed",
						logging.ErrorAttr(prevRevErr),
						slog.String(logging.FieldFailureLocation, "dashboard.service.get_kpis.prev_revenue"),
						slog.String("tenant_id", resolved.TenantID),
						slog.String("company_id", resolved.CompanyID),
					)
				}
			})
			wg.Wait()
		} else {
			safe.GoWG(ctx, &wg, "erp.dashboard.kpi.sales_count", func(ctx context.Context) {
				salesCount, countErr = countEntityTotal(ctx, s.repo, "Sale", currentFilters)
			})
			safe.GoWG(ctx, &wg, "erp.dashboard.kpi.revenue", func(ctx context.Context) {
				revenue, revenueErr = s.repo.Sum(ctx, "Sale", "total", currentFilters)
			})
			safe.GoWG(ctx, &wg, "erp.dashboard.kpi.prev_revenue_fallback", func(ctx context.Context) {
				prevRevenue, prevRevErr = s.repo.Sum(ctx, "Sale", "total", prevFilters)
				if prevRevErr != nil {
					logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.kpi.previous_period_revenue_failed",
						logging.ErrorAttr(prevRevErr),
						slog.String(logging.FieldFailureLocation, "dashboard.service.get_kpis.prev_revenue"),
						slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
						slog.String("tenant_id", resolved.TenantID),
						slog.String("company_id", resolved.CompanyID),
						slog.String("period", string(req.Period)),
						slog.String("module", "dashboard"),
						slog.String("operation", "get_kpis"),
					)
				}
			})
			wg.Wait()
		}

		if countErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx,
				"dashboard.kpi.sales_failed",
				"dashboard.service",
				"get_kpis",
				countErr,
			)
		}
		if revenueErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx,
				"dashboard.kpi.revenue_failed",
				"dashboard.service",
				"get_kpis",
				revenueErr,
			)
		}

		var growth float64
		if prevRevErr == nil {
			if prevRevenue > 0 {
				growth = ((revenue - prevRevenue) / prevRevenue) * 100
			} else if revenue > 0 {
				growth = 100
			}
		}

		// The average sale is what a sale rang up, as on the reports page and
		// the till's history: a return made in the window is not a smaller
		// sale. (Without the SQL path revenue is the sales themselves.)
		if !useSQL {
			grossSales = revenue
		}
		var avgOrder float64
		if salesCount > 0 {
			avgOrder = grossSales / float64(salesCount)
		}

		kpi := types.KPIMetricsResponse{
			Window:       window,
			Revenue:      revenue,
			OrdersCount:  int(salesCount),
			AverageOrder: avgOrder,
			Growth:       growth,
		}

		// --- Redis Caching Save Start ---
		if s.rdb != nil && cacheKey != "" {
			if val, marshalErr := json.Marshal(kpi); marshalErr == nil {
				if setErr := s.rdb.Set(ctx, cacheKey, val, 5*time.Minute).Err(); setErr != nil {
					logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.kpi.cache_save_failed",
						logging.ErrorAttr(setErr),
						slog.String("cache_key", cacheKey),
						slog.String(logging.FieldFailureLocation, "dashboard.service.GetKPIMetrics"),
						slog.String(logging.FieldFailureStep, "redis_set"),
					)
				} else {
					logging.InfraEvent(ctx, slog.LevelInfo, "dashboard.kpi.cache_saved", slog.String("cache_key", cacheKey))
				}
			}
		}
		// --- Redis Caching Save End ---

		return kpi, nil
	})
	select {
	case <-ctx.Done():
		return types.KPIMetricsResponse{}, ctx.Err()
	case result := <-flight:
		if result.Err != nil {
			return types.KPIMetricsResponse{}, result.Err
		}
		return result.Val.(types.KPIMetricsResponse), nil
	}
}

// GetTopProducts ranks the period's best sellers by net revenue, their
// returns taken off.
func (s *DefaultService) GetTopProducts(ctx context.Context, req types.DashboardRequest) (types.TopProductsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetTopProducts")
	defer span.End()
	ctx = logging.WithOperation(ctx, "dashboard", "GetTopProducts")
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.TopProductsResponse{}, err
	}
	if err := requireSalesView(ctx, s.auth); err != nil {
		return types.TopProductsResponse{}, err
	}
	size := req.Limit
	if size <= 0 {
		size = 10
	}
	res := pagination.ResolveWithMax(1, size, 200)

	saleScope, saleOK := sqlRowScope(saleRowScope(ctx, s.auth, resolved.CompanyID))
	if resolved.CompanyID == "" || !saleOK {
		// Without a company, or with a scope SQL cannot express, nothing is
		// ranked rather than products outside it.
		return types.TopProductsResponse{Products: []types.ProductRevenue{}}, nil
	}
	tz := s.companyTimezone(ctx, resolved.CompanyID)
	start, end, _, _ := getPeriodRange(req.Period, validitywindow.Location(tz))
	products, err := s.metrics.RevenueByProduct(ctx, dashboardrepo.SalesWindow{
		TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, Start: start, End: end, TZ: tz, Scope: saleScope,
	}, int(res.Size))
	if err != nil {
		return types.TopProductsResponse{}, logging.LogInfraErrorAndReturn(
			ctx,
			"dashboard.top_products.failed",
			"dashboard.service",
			"get_top_products",
			err,
		)
	}
	return types.TopProductsResponse{Products: products}, nil
}

// periodNetRevenue is the window's net revenue (sales less the returns made
// in it), its sales before returns and its number of sales.
func (s *DefaultService) periodNetRevenue(ctx context.Context, tenantID, companyID string, start, end time.Time, tz string, scope dashboardrepo.RowScope) (net, gross float64, sales int64, err error) {
	daily, err := s.metrics.DailyRevenue(ctx, dashboardrepo.SalesWindow{
		TenantID: tenantID, CompanyID: companyID, Start: start, End: end, TZ: tz, Scope: scope,
	})
	if err != nil {
		return 0, 0, 0, err
	}
	for _, d := range daily {
		net += d.Net
		gross += d.Sales
		sales += d.Transactions
	}
	return net, gross, sales, nil
}

func (s *DefaultService) invalidateDashboardCache(ctx context.Context, tenantID, companyID string) {
	if s.rdb == nil || tenantID == "" {
		return
	}
	// Every change drops the cached figures (one DEL): skipping some within a
	// window left a sale made right after another one off the KPIs for the
	// cache's five minutes.
	periods := []string{"today", "7d", "30d", "90d", "1y"}
	var keys []string
	for _, p := range periods {
		keys = append(keys, fmt.Sprintf("dashboard:data:%s:%s:%s", tenantID, companyID, p))
		keys = append(keys, fmt.Sprintf("dashboard:kpi:%s:%s:%s", tenantID, companyID, p))
	}
	if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "dashboard.cache.invalidation_failed",
			logging.ErrorAttr(err),
			slog.Any("keys", keys),
		)
	} else {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "dashboard.cache.invalidated",
			slog.Any("keys", keys),
		)
	}
}

func countEntityTotal(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	entity string,
	filters map[string]any,
) (int64, error) {
	if advRepo, ok := any(repo).(repository.EntitySearcher); ok {
		return advRepo.CountEntity(ctx, entity, plugincaps.QueryPageParams{Filters: filters})
	}
	res := pagination.Resolve(1, 1)
	_, total, err := repo.List(ctx, entity, pagination.IncludeTotal(filters), res.Size, res.Offset)
	return total, err
}

func normalizeDashboardPeriod(period string) string {
	switch p := strings.ToLower(strings.TrimSpace(period)); p {
	case "today", "7d", "30d", "90d", "1y":
		return p
	default:
		return "30d"
	}
}

func getPeriodRange(period string, loc *time.Location) (currentStart, currentEnd, prevStart, prevEnd time.Time) {
	return periodRangeAt(period, time.Now().In(loc))
}

// Both windows end at the same company-local time on their last calendar day.
func periodRangeAt(period string, now time.Time) (currentStart, currentEnd, prevStart, prevEnd time.Time) {
	days := 30
	switch normalizeDashboardPeriod(period) {
	case "today":
		days = 1
	case "7d":
		days = 7
	case "90d":
		days = 90
	case "1y":
		days = 365
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := midnight.AddDate(0, 0, 1-days)
	return start, now, start.AddDate(0, 0, -days), now.AddDate(0, 0, -days)
}

func dashboardWindow(start, end time.Time, timezone string) types.DashboardWindow {
	return types.DashboardWindow{From: start.Format(time.DateOnly), To: end.Format(time.DateOnly), Timezone: timezone}
}

func completedSaleStatusFilter() map[string]any {
	return map[string]any{"$in": []string{"completed", "partially_refunded"}}
}

// companyTimezone is the company's IANA timezone name, UTC when unset or
// unknown, so revenue days follow the company's calendar.
func (s *DefaultService) companyTimezone(ctx context.Context, companyID string) string {
	return companyTimezone(ctx, s.repo, companyID)
}
