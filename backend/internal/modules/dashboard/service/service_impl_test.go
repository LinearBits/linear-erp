package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// fakeMetrics is the dashboard SQL read side with fixed figures: current for
// a window ending now, prior for the window before it.
type fakeMetrics struct {
	current, prior float64
	// returns is refunded in the current window.
	returns float64
	orders  int64
	err     error
}

func (f *fakeMetrics) DailyRevenue(_ context.Context, w dashboardrepo.SalesWindow) ([]types.DailyRevenue, error) {
	if f.err != nil {
		return nil, f.err
	}
	if time.Since(w.End) < 24*time.Hour {
		return []types.DailyRevenue{{Date: "2026-01-01", Sales: f.current, Returns: f.returns, Net: f.current - f.returns, Transactions: f.orders}}, nil
	}
	if f.prior == 0 {
		return []types.DailyRevenue{}, nil
	}
	return []types.DailyRevenue{{Date: "2025-12-01", Sales: f.prior, Net: f.prior}}, nil
}

func (f *fakeMetrics) RevenueByTender(context.Context, dashboardrepo.SalesWindow) ([]types.TenderRevenue, error) {
	return []types.TenderRevenue{}, f.err
}

func (f *fakeMetrics) RevenueByCashier(context.Context, dashboardrepo.SalesWindow) ([]types.CashierRevenue, error) {
	return []types.CashierRevenue{}, f.err
}

func (f *fakeMetrics) RevenueByProduct(context.Context, dashboardrepo.SalesWindow, int) ([]types.ProductRevenue, error) {
	return []types.ProductRevenue{}, f.err
}

func (f *fakeMetrics) RevenueByCategory(context.Context, dashboardrepo.SalesWindow) ([]types.CategoryRevenue, error) {
	return []types.CategoryRevenue{}, f.err
}

func (f *fakeMetrics) LowStockCountAndSample(context.Context, string, string, int, dashboardrepo.RowScope) (int64, []map[string]any, error) {
	return 0, []map[string]any{}, f.err
}

// newMetricsTestService is NewService over reg with metrics as its SQL read side.
func newMetricsTestService(repo *stubDashboardRepo, reg pluginkit.ServiceRegistry, metrics metricsReader) *DefaultService {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg})).(*DefaultService)
	svc.metrics = metrics
	svc.auth = permissiveDashAuth{}
	return svc
}

func adminScopeCtx() context.Context {
	return tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
}

func TestDefaultService_GetDashboardData(t *testing.T) {
	repo := &stubDashboardRepo{}
	r := pluginkit.NewServiceRegistry()
	port := crud.NewCRUDPort(repo)
	r.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(port))
	r.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(port))
	r.Register(plugincaps.CapCustomerLookup, plugincaps.NewCRUDCustomerLookup(port))
	svc := newMetricsTestService(repo, r, &fakeMetrics{})

	out, err := svc.GetDashboardData(adminScopeCtx(), types.DashboardRequest{})
	if err != nil {
		t.Fatalf("GetDashboardData: %v", err)
	}
	if out.Metrics["total_products"] != int64(0) {
		t.Errorf("expected zero counts; got %v", out.Metrics)
	}
	if out.RecentSales == nil {
		t.Error("expected RecentSales slice")
	}
	if out.StockAlerts == nil {
		t.Error("expected StockAlerts slice")
	}
}

func TestDefaultService_GetKPIMetrics_ReadsTheRevenueQuery(t *testing.T) {
	repo := &stubDashboardRepo{}
	svc := newMetricsTestService(repo, pluginkit.NewServiceRegistry(), &fakeMetrics{current: 1500, orders: 3})

	out, err := svc.GetKPIMetrics(adminScopeCtx(), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatalf("GetKPIMetrics: %v", err)
	}
	if out.Revenue != 1500 || out.OrdersCount != 3 || out.AverageOrder != 500 {
		t.Fatalf("kpi = %+v, want revenue 1500 over 3 orders", out)
	}
	if repo.sumEntity != "" {
		t.Fatalf("company KPIs must not sum sale rows, got %s.%s", repo.sumEntity, repo.sumField)
	}
}

type blockedKPIMetrics struct {
	fakeMetrics
	started     chan struct{}
	release     chan struct{}
	startedOnce sync.Once
}

func (f *blockedKPIMetrics) DailyRevenue(ctx context.Context, window dashboardrepo.SalesWindow) ([]types.DailyRevenue, error) {
	f.startedOnce.Do(func() { close(f.started) })
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-f.release:
		return f.fakeMetrics.DailyRevenue(ctx, window)
	}
}

func TestDefaultService_GetKPIMetrics_CanceledCallerDoesNotFailSharedRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		metrics := &blockedKPIMetrics{
			fakeMetrics: fakeMetrics{current: 1500, orders: 3},
			started:     make(chan struct{}),
			release:     make(chan struct{}),
		}
		svc := newMetricsTestService(&stubDashboardRepo{}, pluginkit.NewServiceRegistry(), metrics)
		req := types.DashboardRequest{Period: "30d"}
		firstCtx, cancelFirst := context.WithCancel(adminScopeCtx())
		defer cancelFirst()
		firstResult := make(chan error, 1)
		go func() {
			_, err := svc.GetKPIMetrics(firstCtx, req)
			firstResult <- err
		}()
		<-metrics.started

		type result struct {
			kpi types.KPIMetricsResponse
			err error
		}
		secondResult := make(chan result, 1)
		go func() {
			kpi, err := svc.GetKPIMetrics(adminScopeCtx(), req)
			secondResult <- result{kpi: kpi, err: err}
		}()
		synctest.Wait()
		cancelFirst()
		synctest.Wait()
		select {
		case err := <-firstResult:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("canceled caller received %v, want context.Canceled", err)
			}
		default:
			t.Error("canceled caller did not return before the shared read finished")
		}

		close(metrics.release)
		if got := <-secondResult; got.err != nil || got.kpi.Revenue != 1500 || got.kpi.OrdersCount != 3 {
			t.Errorf("live caller received %+v, %v, want revenue 1500 over 3 orders", got.kpi, got.err)
		}
	})
}

// The average sale is what a sale rang up (as on the reports page): a return
// made in the window lowers the revenue, not the size of the sales.
func TestDefaultService_GetKPIMetrics_AverageSaleIsBeforeReturns(t *testing.T) {
	svc := newMetricsTestService(&stubDashboardRepo{}, pluginkit.NewServiceRegistry(), &fakeMetrics{current: 952, returns: 42, orders: 4})
	out, err := svc.GetKPIMetrics(adminScopeCtx(), types.DashboardRequest{Period: "today"})
	if err != nil {
		t.Fatalf("GetKPIMetrics: %v", err)
	}
	if out.Revenue != 910 || out.OrdersCount != 4 || out.AverageOrder != 238 {
		t.Fatalf("kpi = %+v, want revenue 910, 4 sales averaging 238", out)
	}
}

func TestDefaultService_GetDashboardSales_UsesAggregateSQL(t *testing.T) {
	repo := &stubDashboardRepo{}
	svc := newMetricsTestService(repo, pluginkit.NewServiceRegistry(), &fakeMetrics{current: 100, prior: 60, returns: 20, orders: 3})

	out, err := svc.GetDashboardSales(adminScopeCtx(), types.DashboardRequest{Period: "7d"})
	if err != nil {
		t.Fatalf("GetDashboardSales: %v", err)
	}
	if len(out.DailySales) != 1 || out.TotalSales != 80 {
		t.Fatalf("sales = %+v, want the daily revenue series", out)
	}
	if !out.SeriesAvailable || out.Window.From == "" || out.Window.To == "" ||
		out.Comparison == nil || out.Comparison.GrossSales != 100 ||
		out.Comparison.PriorGrossSales != 60 || out.Comparison.Transactions != 3 {
		t.Fatalf("sales = %+v, want a company window and gross sales comparison", out)
	}
	if repo.saleTrendListFilters != nil {
		t.Fatal("expected aggregate SQL path without 500-row Sale list")
	}
}

func TestDefaultService_GetKPIMetrics_Growth(t *testing.T) {
	svc := newMetricsTestService(&stubDashboardRepo{}, pluginkit.NewServiceRegistry(), &fakeMetrics{current: 1500, prior: 1000})

	out, err := svc.GetKPIMetrics(adminScopeCtx(), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatalf("GetKPIMetrics: %v", err)
	}

	// Growth should be (1500-1000)/1000 * 100 = 50%
	if out.Growth != 50 {
		t.Errorf("expected 50%% growth, got %f", out.Growth)
	}
}

func TestDefaultService_GetDashboardSales_RevenueError(t *testing.T) {
	svc := newMetricsTestService(&stubDashboardRepo{}, pluginkit.NewServiceRegistry(), &fakeMetrics{err: errors.New("database connection lost")})

	_, err := svc.GetDashboardSales(adminScopeCtx(), types.DashboardRequest{Period: "7d"})
	if err == nil {
		t.Fatal("expected GetDashboardSales to return error when the revenue query fails, got nil")
	}
}

type stubDashboardRepo struct {
	testutil.StubEntityRepository
	// mu guards sumEntity/sumField, which the service writes from the concurrent
	// current/previous-period Sum goroutines.
	mu                   sync.Mutex
	sumEntity            string
	sumField             string
	sumErr               error
	mockRevenue          float64
	prevRevenue          float64
	saleTrendListFilters map[string]any // Sale list used by GetDashboardSales (page size 500)
}

func (s *stubDashboardRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	if entity == "Sale" && limit == 500 && offset == 0 {
		s.saleTrendListFilters = filters
	}
	return s.StubEntityRepository.List(ctx, entity, filters, limit, offset)
}

func (s *stubDashboardRepo) Sum(_ context.Context, entity, field string, filters map[string]any) (float64, error) {
	if s.sumErr != nil {
		return 0, s.sumErr
	}
	s.mu.Lock()
	s.sumEntity = entity
	s.sumField = field
	s.mu.Unlock()
	// The service queries the current and previous periods concurrently, so the
	// stub must classify by the window it was handed — not by call order (which
	// is non-deterministic and would race on shared state). The current window
	// ends at ~now; the previous window ends a full period earlier.
	if filters != nil {
		if ca, ok := filters["created_at"].(map[string]any); ok {
			if lte, ok := ca["$lte"].(time.Time); ok {
				if time.Since(lte) < 24*time.Hour {
					return s.mockRevenue, nil // current period
				}
				return s.prevRevenue, nil // previous period
			}
		}
	}
	return 0, nil
}

func (s *stubDashboardRepo) Get(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, errors.New("not found")
}

func (s *stubDashboardRepo) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if out["id"] == nil || out["id"] == "" {
		out["id"] = "gen-id"
	}
	return out, nil
}

func (s *stubDashboardRepo) Update(_ context.Context, _, _ string, payload map[string]any) (map[string]any, error) {
	return payload, nil
}

func (s *stubDashboardRepo) Delete(_ context.Context, _, _ string) (bool, error) { return true, nil }

func (s *stubDashboardRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

var _ plugincaps.CRUDPort = crud.NewCRUDPort((*stubDashboardRepo)(nil))

func TestCompletedSaleStatusFilter(t *testing.T) {
	got := completedSaleStatusFilter()
	in, ok := got["$in"].([]string)
	if !ok {
		t.Fatalf("expected $in filter, got %#v", got)
	}
	want := map[string]bool{"completed": true, "partially_refunded": true}
	if len(in) != len(want) {
		t.Fatalf("statuses = %v, want completed+partially_refunded", in)
	}
	for _, s := range in {
		if !want[s] {
			t.Fatalf("unexpected status %q", s)
		}
	}
}
