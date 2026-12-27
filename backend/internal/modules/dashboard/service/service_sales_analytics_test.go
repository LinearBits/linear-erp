package service

import (
	"context"
	"math"
	"testing"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type extFakeMetrics struct {
	fakeMetrics
	hourlyWindows []dashboardrepo.SalesWindow
	weeklyWindows []dashboardrepo.SalesWindow
	totalWindows  []dashboardrepo.SalesWindow
	locWindows    []dashboardrepo.SalesWindow
	regWindows    []dashboardrepo.SalesWindow
	hourlyRows    []types.HourlyRevenue
	weeklyRows    []types.WeeklyRevenue
	locationRows  []types.LocationRevenue
	registerRows  []types.RegisterRevenue
	prevTotals    plugincaps.SalesWindowTotals
}

func (f *extFakeMetrics) DailyRevenue(_ context.Context, _ dashboardrepo.SalesWindow) ([]types.DailyRevenue, error) {
	return []types.DailyRevenue{{Date: "2026-09-25", Sales: f.current, Returns: f.returns, Net: f.current - f.returns, Transactions: f.orders}}, f.err
}

func (f *extFakeMetrics) HourlyRevenue(_ context.Context, w dashboardrepo.SalesWindow) ([]types.HourlyRevenue, error) {
	f.hourlyWindows = append(f.hourlyWindows, w)
	return f.hourlyRows, f.err
}

func (f *extFakeMetrics) WeeklyRevenue(_ context.Context, w dashboardrepo.SalesWindow) ([]types.WeeklyRevenue, error) {
	f.weeklyWindows = append(f.weeklyWindows, w)
	return f.weeklyRows, f.err
}

func (f *extFakeMetrics) RevenueByLocation(_ context.Context, w dashboardrepo.SalesWindow) ([]types.LocationRevenue, error) {
	f.locWindows = append(f.locWindows, w)
	return f.locationRows, f.err
}

func (f *extFakeMetrics) RevenueByRegister(_ context.Context, w dashboardrepo.SalesWindow) ([]types.RegisterRevenue, error) {
	f.regWindows = append(f.regWindows, w)
	return f.registerRows, f.err
}

func (f *extFakeMetrics) SalesWindowTotals(_ context.Context, w dashboardrepo.SalesWindow) (plugincaps.SalesWindowTotals, error) {
	f.totalWindows = append(f.totalWindows, w)
	return f.prevTotals, f.err
}

func TestGetSalesAnalytics_GranularityFiltersAndComparison(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Warehouse", map[string]any{"id": "wh-downtown", "tenant_id": "t1", "company_id": "c1", "name": "Downtown Shop"})
	repo.Seed("Warehouse", map[string]any{"id": "wh-mall", "tenant_id": "t1", "company_id": "c1", "name": "Mall Kiosk"})

	metrics := &extFakeMetrics{
		fakeMetrics: fakeMetrics{current: 500, returns: 50, orders: 10},
		hourlyRows: []types.HourlyRevenue{
			{Hour: "2026-09-25 09:00", Date: "2026-09-25", HourOfDay: 9, Sales: 200, Returns: 0, Net: 200, Transactions: 4},
			{Hour: "2026-09-25 14:00", Date: "2026-09-25", HourOfDay: 14, Sales: 300, Returns: 50, Net: 250, Transactions: 6},
		},
		weeklyRows: []types.WeeklyRevenue{
			{WeekStart: "2024-01-01", Sales: 1200, Returns: 100, Net: 1100, Transactions: 22},
			{WeekStart: "2026-09-21", Sales: 500, Returns: 50, Net: 450, Transactions: 10},
		},
		locationRows: []types.LocationRevenue{
			{WarehouseID: "wh-downtown", WarehouseName: "", Sales: 500, Returns: 50, Net: 450, Transactions: 10},
		},
		registerRows: []types.RegisterRevenue{
			{RegisterID: "reg-1", RegisterName: "Downtown Till 1", WarehouseID: "wh-downtown", Sales: 500, Returns: 50, Net: 450, Transactions: 10},
		},
		prevTotals: plugincaps.SalesWindowTotals{
			Total: 400, Returns: 100, Net: 300, Count: 8,
		},
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repo),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	svc.metrics = metrics
	svc.auth = permissiveDashAuth{}

	t.Run("hourly granularity forwards warehouse and register filters and computes comparison deltas", func(t *testing.T) {
		res, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom:        "2026-09-24",
			DateTo:          "2026-09-25",
			Granularity:     "hourly",
			WarehouseID:     "wh-downtown",
			RegisterID:      "reg-1",
			ComparePrevious: true,
		})
		if err != nil {
			t.Fatalf("GetSalesAnalytics hourly: %v", err)
		}
		if res.Granularity != "hourly" || res.WarehouseID != "wh-downtown" || res.RegisterID != "reg-1" {
			t.Fatalf("unexpected response metadata: %+v", res)
		}
		if len(res.Hourly) != 2 {
			t.Fatalf("expected 2 hourly buckets, got %d", len(res.Hourly))
		}
		if len(metrics.hourlyWindows) != 1 || metrics.hourlyWindows[0].WarehouseID != "wh-downtown" || metrics.hourlyWindows[0].RegisterID != "reg-1" {
			t.Fatalf("expected warehouse/register filter forwarded to HourlyRevenue: %+v", metrics.hourlyWindows)
		}
		if len(res.ByLocation) != 1 || res.ByLocation[0].WarehouseName != "Downtown Shop" {
			t.Fatalf("expected warehouse name enriched via CRUD port, got %+v", res.ByLocation)
		}
		if res.PreviousPeriod == nil {
			t.Fatal("expected PreviousPeriod to be populated when ComparePrevious=true")
		}
		if res.PreviousPeriod.DateFrom != "2026-09-22" || res.PreviousPeriod.DateTo != "2026-09-23" {
			t.Fatalf("unexpected previous window %s..%s", res.PreviousPeriod.DateFrom, res.PreviousPeriod.DateTo)
		}
		// Net: current 450 vs previous 300 => +50%
		if res.PreviousPeriod.NetDeltaPct == nil || math.Abs(*res.PreviousPeriod.NetDeltaPct-50.0) > 0.01 {
			t.Fatalf("expected NetDeltaPct=50.0, got %+v", res.PreviousPeriod.NetDeltaPct)
		}
	})

	t.Run("a window the clocks go forward in is compared with as many days", func(t *testing.T) {
		repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "America/New_York"})
		t.Cleanup(func() { repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "UTC"}) })
		res, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom: "2026-03-01", DateTo: "2026-03-30", ComparePrevious: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if res.PreviousPeriod == nil || res.PreviousPeriod.DateFrom != "2026-01-30" || res.PreviousPeriod.DateTo != "2026-02-28" {
			t.Fatalf("previous period = %+v, want the 30 days 2026-01-30..2026-02-28", res.PreviousPeriod)
		}
	})

	t.Run("weekly granularity supports multi-year historical windows up to 5 years", func(t *testing.T) {
		res, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom:    "2023-01-01",
			DateTo:      "2026-09-25",
			Granularity: "weekly",
		})
		if err != nil {
			t.Fatalf("GetSalesAnalytics multi-year weekly: %v", err)
		}
		if res.Granularity != "weekly" || len(res.Weekly) != 2 {
			t.Fatalf("expected 2 weekly buckets, got %+v", res.Weekly)
		}
	})

	t.Run("enforces per-granularity window caps and rejects unknown granularity", func(t *testing.T) {
		if _, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom:    "2026-01-01",
			DateTo:      "2026-03-01",
			Granularity: "hourly",
		}); err == nil {
			t.Fatal("expected validation error for hourly range > 31 days")
		}
		if _, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom:    "2020-01-01",
			DateTo:      "2026-09-25",
			Granularity: "weekly",
		}); err == nil {
			t.Fatal("expected validation error for weekly range > 1826 days")
		}
		if _, err := svc.GetSalesAnalytics(adminScopeCtx(), types.SalesAnalyticsRequest{
			DateFrom:    "2026-09-01",
			DateTo:      "2026-09-25",
			Granularity: "minutely",
		}); err == nil {
			t.Fatal("expected validation error for invalid granularity")
		}
	})
}
