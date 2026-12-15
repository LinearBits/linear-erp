package service

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// dashboard:view opens the page; the shop's takings still need sale:view. A
// stock clerk (or a help-centre author) with a dashboard must not read
// revenue, best sellers or the latest sales through the dashboard functions.
func TestSalesFiguresNeedSaleView(t *testing.T) {
	svc := newScopeTestService(newOwnerRowsRepo(), denyDashAuth{denyEntity: "sale"}, nil)
	ctx := scopeCtx("inventory_staff")
	forbidden := func(name string, err error) {
		t.Helper()
		if apperr.ToCode(err) != apperr.CodeForbidden {
			t.Errorf("%s: err = %v, want forbidden", name, err)
		}
	}
	_, err := svc.GetKPIMetrics(ctx, types.DashboardRequest{Period: "today"})
	forbidden("getKPIMetrics", err)
	_, err = svc.GetDashboardSales(ctx, types.DashboardRequest{Period: "7d"})
	forbidden("getDashboardSales", err)
	_, err = svc.GetTopProducts(ctx, types.DashboardRequest{Period: "7d"})
	forbidden("getTopProducts", err)
	_, err = svc.GetSalesAnalytics(ctx, types.SalesAnalyticsRequest{})
	forbidden("getSalesAnalytics", err)
}

// The dashboard counters leave out what the caller may not view, and a
// reduced answer neither reads nor fills the company's cache.
func TestDashboardDataLeavesOutWhatTheCallerMayNotView(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	repo := newOwnerRowsRepo()

	full, err := newScopeTestService(repo, permissiveDashAuth{}, rdb).GetDashboardData(scopeCtx("admin"), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatal(err)
	}
	if full.Metrics["total_sales"] != int64(3) || len(full.RecentSales) != 3 {
		t.Fatalf("owner: total_sales=%v recent=%d, want 3/3", full.Metrics["total_sales"], len(full.RecentSales))
	}

	clerk, err := newScopeTestService(repo, denyDashAuth{denyEntity: "sale"}, rdb).GetDashboardData(scopeCtx("inventory_staff"), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatal(err)
	}
	if clerk.Metrics["total_sales"] != int64(0) || len(clerk.RecentSales) != 0 || len(clerk.TopProducts) != 0 || len(clerk.SalesByTender) != 0 {
		t.Fatalf("clerk read sales: %+v recent=%d", clerk.Metrics, len(clerk.RecentSales))
	}
	if clerk.Metrics["total_products"] != int64(1) || clerk.Metrics["total_invoices"] != int64(3) {
		t.Fatalf("clerk lost figures it may view: %+v", clerk.Metrics)
	}

	// The owner still reads the full, cached figures afterwards.
	again, err := newScopeTestService(repo, permissiveDashAuth{}, rdb).GetDashboardData(scopeCtx("admin"), types.DashboardRequest{Period: "30d"})
	if err != nil || len(again.RecentSales) != 3 {
		t.Fatalf("owner after clerk: recent=%d err=%v, want 3", len(again.RecentSales), err)
	}
}
