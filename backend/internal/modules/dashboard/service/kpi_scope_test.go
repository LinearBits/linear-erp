package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// companyScopeAuth mimics authcore's "company" data scope: it pins the
// caller's company, which does not narrow the dashboard.
type companyScopeAuth struct{ permissiveDashAuth }

func (companyScopeAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	filters["company_id"] = "c1"
	return filters
}

// ownerRowsRepo filters seeded rows by tenant, company and owner, the
// predicates the dashboard's scope adds; other filters are ignored.
type ownerRowsRepo struct {
	testutil.StubEntityRepository
	mu   sync.Mutex
	rows map[string][]map[string]any
	// recent is the last sorted query (the recent-sales read).
	recent plugincaps.QueryPageParams
}

func (r *ownerRowsRepo) QueryEntityData(_ context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	r.mu.Lock()
	r.recent = params
	r.mu.Unlock()
	for _, row := range r.match(entity, params.Filters) {
		if err := cb(row); err != nil {
			return err
		}
	}
	return nil
}

func (r *ownerRowsRepo) match(entity string, filters map[string]any) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []map[string]any
	for _, row := range r.rows[entity] {
		ok := true
		for _, k := range []string{"tenant_id", "company_id", "created_by"} {
			if v, set := filters[k]; set && row[k] != v {
				ok = false
			}
		}
		if ok {
			out = append(out, row)
		}
	}
	return out
}

func (r *ownerRowsRepo) List(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	rows := r.match(entity, filters)
	return rows, int64(len(rows)), nil
}

func (r *ownerRowsRepo) Sum(_ context.Context, entity, field string, filters map[string]any) (float64, error) {
	var sum float64
	for _, row := range r.match(entity, filters) {
		sum += row[field].(float64)
	}
	return sum, nil
}

func (r *ownerRowsRepo) Get(context.Context, string, string) (map[string]any, error) {
	return nil, errors.New("not found")
}

func (r *ownerRowsRepo) add(entity string, row map[string]any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[entity] = append(r.rows[entity], row)
}

func row(owner string, total float64) map[string]any {
	return map[string]any{"tenant_id": "t1", "company_id": "c1", "created_by": owner, "total": total}
}

func newOwnerRowsRepo() *ownerRowsRepo {
	return &ownerRowsRepo{rows: map[string][]map[string]any{
		"Sale":     {row("u-own", 100), row("u-other", 50), row("u-own", 25)},
		"Invoice":  {row("u-own", 1), row("u-other", 1), row("u-other", 1)},
		"Customer": {row("u-own", 0), row("u-other", 0)},
		"Product":  {row("u-other", 0)},
	}}
}

// ownerRowsMetrics is the dashboard SQL read side over ownerRowsRepo: sales
// revenue is the grand total of the tenant's company rows in scope.
type ownerRowsMetrics struct{ repo *ownerRowsRepo }

func (m ownerRowsMetrics) filters(tenantID, companyID string, scope dashboardrepo.RowScope) map[string]any {
	f := map[string]any{"tenant_id": tenantID, "company_id": companyID}
	for k, v := range scope {
		f[k] = v
	}
	return f
}

func (m ownerRowsMetrics) DailyRevenue(_ context.Context, w dashboardrepo.SalesWindow) ([]types.DailyRevenue, error) {
	rows := m.repo.match("Sale", m.filters(w.TenantID, w.CompanyID, w.Scope))
	var total float64
	for _, r := range rows {
		total += r["total"].(float64)
	}
	return []types.DailyRevenue{{Date: "2026-01-01", Sales: total, Net: total, Transactions: int64(len(rows))}}, nil
}

func (ownerRowsMetrics) RevenueByTender(context.Context, dashboardrepo.SalesWindow) ([]types.TenderRevenue, error) {
	return []types.TenderRevenue{}, nil
}

func (ownerRowsMetrics) RevenueByCashier(context.Context, dashboardrepo.SalesWindow) ([]types.CashierRevenue, error) {
	return []types.CashierRevenue{}, nil
}

func (ownerRowsMetrics) RevenueByProduct(context.Context, dashboardrepo.SalesWindow, int) ([]types.ProductRevenue, error) {
	return []types.ProductRevenue{}, nil
}

func (ownerRowsMetrics) RevenueByCategory(context.Context, dashboardrepo.SalesWindow) ([]types.CategoryRevenue, error) {
	return []types.CategoryRevenue{}, nil
}

func (ownerRowsMetrics) LowStockCountAndSample(context.Context, string, string, int, dashboardrepo.RowScope) (int64, []map[string]any, error) {
	return 0, []map[string]any{}, nil
}

func newScopeTestService(repo *ownerRowsRepo, auth plugincaps.AuthorizationPort, rdb *redis.Client) *DefaultService {
	return &DefaultService{
		repo:    crud.NewCRUDPort(repo),
		rdb:     rdb,
		auth:    auth,
		metrics: ownerRowsMetrics{repo: repo},
	}
}

func scopeCtx(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u-own", Role: role,
	})
}

func TestGetKPIMetrics_FollowsCallerDataScope(t *testing.T) {
	cases := []struct {
		name        string
		auth        plugincaps.AuthorizationPort
		wantRevenue float64
		wantOrders  int
	}{
		{"no narrowing", permissiveDashAuth{}, 175, 3},
		{"company scope", companyScopeAuth{}, 175, 3},
		{"own records", ownScopeAuth{}, 125, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newScopeTestService(newOwnerRowsRepo(), tc.auth, nil)
			out, err := svc.GetKPIMetrics(scopeCtx("cashier"), types.DashboardRequest{Period: "30d"})
			if err != nil {
				t.Fatal(err)
			}
			if out.Revenue != tc.wantRevenue || out.OrdersCount != tc.wantOrders {
				t.Fatalf("revenue=%v orders=%d, want %v/%d", out.Revenue, out.OrdersCount, tc.wantRevenue, tc.wantOrders)
			}
		})
	}
}

func TestGetDashboardSales_FollowsCallerDataScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		auth plugincaps.AuthorizationPort
		want float64
	}{
		{"company scope", companyScopeAuth{}, 175},
		{"own records", ownScopeAuth{}, 125},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newScopeTestService(newOwnerRowsRepo(), tc.auth, nil)
			out, err := svc.GetDashboardSales(scopeCtx("cashier"), types.DashboardRequest{Period: "7d"})
			if err != nil || out.TotalSales != tc.want {
				t.Fatalf("total=%v err=%v, want %v", out.TotalSales, err, tc.want)
			}
		})
	}
}

func TestGetKPIMetrics_ScopedResultsDoNotShareCompanyCache(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	repo := newOwnerRowsRepo()
	// One service, so both callers share the Redis cache and singleflight group.
	svc := newScopeTestService(repo, companyScopeAuth{}, rdb)
	kpi := func(auth plugincaps.AuthorizationPort) (types.KPIMetricsResponse, error) {
		svc.auth = auth
		return svc.GetKPIMetrics(scopeCtx("cashier"), types.DashboardRequest{Period: "30d"})
	}

	if out, err := kpi(companyScopeAuth{}); err != nil || out.Revenue != 175 {
		t.Fatalf("company = %v, %v", out.Revenue, err)
	}
	if !mr.Exists("dashboard:kpi:t1:c1:30d") {
		t.Fatalf("company KPI not cached; keys = %v", mr.Keys())
	}
	if out, err := kpi(ownScopeAuth{}); err != nil || out.Revenue != 125 {
		t.Fatalf("own caller got %v (%v), want 125 — served the company cache?", out.Revenue, err)
	}
	if keys := mr.Keys(); len(keys) != 1 {
		t.Fatalf("own-scoped result was cached: keys = %v", keys)
	}

	repo.add("Sale", row("u-own", 10))
	if out, _ := kpi(companyScopeAuth{}); out.Revenue != 175 {
		t.Fatalf("company caller should hit its cache, got %v", out.Revenue)
	}
	if out, _ := kpi(ownScopeAuth{}); out.Revenue != 135 {
		t.Fatalf("own caller should read live, got %v", out.Revenue)
	}
	svc.invalidateDashboardCache(context.Background(), "t1", "c1")
	if out, _ := kpi(companyScopeAuth{}); out.Revenue != 185 {
		t.Fatalf("company caller after invalidation = %v, want 185", out.Revenue)
	}
	// A second sale right after the first one shows too: no invalidation is
	// skipped for having come soon after another.
	repo.add("Sale", row("u-own", 10))
	svc.invalidateDashboardCache(context.Background(), "t1", "c1")
	if out, _ := kpi(companyScopeAuth{}); out.Revenue != 195 {
		t.Fatalf("company caller after a second invalidation = %v, want 195", out.Revenue)
	}
}

func TestScopeKey(t *testing.T) {
	if scopeKey(nil, nil) != "" {
		t.Fatal("company-wide callers must keep the plain singleflight key")
	}
	a := scopeKey(map[string]any{"created_by": "u1"})
	b := scopeKey(map[string]any{"created_by": "u2"})
	if a == "" || a == b || !strings.Contains(a, "u1") {
		t.Fatalf("scope keys not per user: %q %q", a, b)
	}
}

// With the real authcore resolver, a cashier ("own records" by default) sees
// only their own invoices and the sales they rang up; a manager
// (company scope) sees all of them. Customer and Product are not in the
// data-scope entity set, so those stay company-wide for both, exactly as
// their entity lists do.
func TestGetDashboardData_RealDataScopeResolver(t *testing.T) {
	cases := []struct {
		role         string
		wantInvoices int64
		wantSales    int64
		wantCached   bool
	}{
		{"cashier", 1, 2, false},
		{"manager", 3, 3, true},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			mr := miniredis.RunT(t)
			rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { _ = rdb.Close() })
			svc := newScopeTestService(newOwnerRowsRepo(), authztest.RealAuthorizationPort(), rdb)
			out, err := svc.GetDashboardData(scopeCtx(tc.role), types.DashboardRequest{Period: "30d"})
			if err != nil {
				t.Fatal(err)
			}
			if out.Metrics["total_invoices"] != tc.wantInvoices {
				t.Fatalf("total_invoices = %v, want %d", out.Metrics["total_invoices"], tc.wantInvoices)
			}
			if out.Metrics["total_sales"] != tc.wantSales || out.Metrics["total_customers"] != int64(2) {
				t.Fatalf("sales/customers = %v/%v, want %d/2", out.Metrics["total_sales"], out.Metrics["total_customers"], tc.wantSales)
			}
			if got := mr.Exists("dashboard:data:t1:c1:30d"); got != tc.wantCached {
				t.Fatalf("cached = %v, want %v", got, tc.wantCached)
			}
		})
	}
}

func TestGetDashboardData_OwnScopeNarrowsEveryFigure(t *testing.T) {
	repo := newOwnerRowsRepo()
	svc := newScopeTestService(repo, ownScopeAuth{}, nil)
	out, err := svc.GetDashboardData(scopeCtx("cashier"), types.DashboardRequest{Period: "30d"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"total_sales": 2, "total_invoices": 1, "total_customers": 1, "total_products": 0}
	for k, v := range want {
		if out.Metrics[k] != v {
			t.Errorf("%s = %v, want %d", k, out.Metrics[k], v)
		}
	}
	// The recent sales are the caller's own, newest first.
	if repo.recent.Filters["created_by"] != "u-own" || repo.recent.Sort != "-created_at" || repo.recent.Limit != 5 {
		t.Errorf("recent sales query = %+v, want created_by=u-own, newest first, 5 rows", repo.recent)
	}
	if len(out.RecentSales) != 2 {
		t.Errorf("recent sales = %v, want the caller's 2 sales", out.RecentSales)
	}
	if len(out.StockAlerts) != 0 {
		t.Errorf("stock alerts = %v, want none without a scoped low-stock source", out.StockAlerts)
	}
}

// scopeRecordingPool records the raw-SQL queries and then fails them.
type scopeRecordingPool struct {
	errStubPool
	mu   sync.Mutex
	sqls []string
	args [][]any
}

func (p *scopeRecordingPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.mu.Lock()
	p.sqls, p.args = append(p.sqls, sql), append(p.args, args)
	p.mu.Unlock()
	return nil, errors.New("recorded")
}

func TestRawSQLPaths_CarryOwnerPredicateForOwnScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		auth      plugincaps.AuthorizationPort
		wantOwner bool
	}{
		{"company scope", companyScopeAuth{}, false},
		{"own records", ownScopeAuth{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reporting := newMemSalesReporting()
			reporting.fail = true
			svc := newScopeTestService(newOwnerRowsRepo(), tc.auth, nil)
			svc.metrics = dashboardrepo.NewPortReaderFrom(reporting, nil, nil, nil)
			ctx := scopeCtx("cashier")
			_, _ = svc.GetKPIMetrics(ctx, types.DashboardRequest{Period: "30d"})
			_, _ = svc.GetDashboardSales(ctx, types.DashboardRequest{Period: "30d"})
			_, _ = svc.GetTopProducts(ctx, types.DashboardRequest{})
			windows := reporting.recorded()
			if len(windows) < 4 {
				t.Fatalf("expected revenue and ranking reads, got %d", len(windows))
			}
			for i, w := range windows {
				owner, hasOwner := w.Scope["created_by"]
				if hasOwner != tc.wantOwner {
					t.Fatalf("read %d owner scope = %v, want %v: %v", i, hasOwner, tc.wantOwner, w.Scope)
				}
				if tc.wantOwner && owner != "u-own" {
					t.Fatalf("read %d owner = %v", i, owner)
				}
			}
		})
	}
}

func TestQueryWidgetData_OwnScopeWidgets(t *testing.T) {
	reporting := newMemSalesReporting()
	svc := newConfigTestService(t, &scopeRecordingPool{}, nil, nil)
	svc.metrics = dashboardrepo.NewPortReaderFrom(reporting, nil, nil, nil)
	svc.auth = ownScopeAuth{}
	ctx := adminCtx(t)
	scope := tenant.FromContext(ctx)

	if _, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		WidgetTypeKey: "financial-summary",
	}); err == nil {
		t.Fatal("own-records caller got a company financial statement")
	}

	_, _ = svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		WidgetTypeKey: "chart-timeseries",
		Config:        map[string]any{"entity": "Sale", "period": "30d"},
	})
	if windows := reporting.recorded(); len(windows) != 1 || windows[0].Scope["created_by"] != "u-own" {
		t.Fatalf("revenue chart not narrowed to own sales: %+v", windows)
	}
}
