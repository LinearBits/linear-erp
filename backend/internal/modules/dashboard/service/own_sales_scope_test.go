package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	dashboardrepo "github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type memRows struct {
	rows [][]any
	at   int
}

func (r *memRows) Close()                                       {}
func (r *memRows) Err() error                                   { return nil }
func (r *memRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (r *memRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *memRows) Next() bool                                   { r.at++; return r.at <= len(r.rows) }
func (r *memRows) Values() ([]any, error)                       { return r.rows[r.at-1], nil }
func (r *memRows) RawValues() [][]byte                          { return nil }
func (r *memRows) Conn() *pgx.Conn                              { return nil }
func (r *memRows) Scan(dest ...any) error {
	for i, v := range r.rows[r.at-1] {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(v))
	}
	return nil
}

// ownTypeAuth is an "own records" role: the sales list is not narrowed, the
// sales figures are.
type ownTypeAuth struct{ permissiveDashAuth }

func (ownTypeAuth) DataScopeType(context.Context, string) string { return "own" }

func (ownTypeAuth) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	if entity == plugincaps.SaleFigures {
		filters["created_by"] = tenant.FromContext(ctx).UserID
	}
	return filters
}

// A cashier ("own records") sees revenue and order counts from the sales
// they rang up; a manager sees the company's. Sale stays out of
// data_scope_entities, so this is the dashboard's own narrowing.
func TestSalesKPIs_OwnRecordsRoleSeesOwnSales(t *testing.T) {
	cases := []struct {
		role        string
		wantRevenue float64
		wantOrders  int
	}{
		{"cashier", 125, 2},
		{"manager", 175, 3},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			for name, sqlPath := range map[string]bool{"sql": true, "entity": false} {
				svc := newScopeTestService(newOwnerRowsRepo(), authztest.RealAuthorizationPort(), nil)
				reporting := newMemSalesReporting()
				if sqlPath {
					svc.metrics = dashboardrepo.NewPortReaderFrom(reporting, nil, nil, nil)
				}
				ctx := scopeCtx(tc.role)
				kpi, err := svc.GetKPIMetrics(ctx, types.DashboardRequest{Period: "30d"})
				if err != nil {
					t.Fatal(err)
				}
				if kpi.Revenue != tc.wantRevenue || kpi.OrdersCount != tc.wantOrders {
					t.Fatalf("%s: revenue=%v orders=%d, want %v/%d", name, kpi.Revenue, kpi.OrdersCount, tc.wantRevenue, tc.wantOrders)
				}
				sales, err := svc.GetDashboardSales(ctx, types.DashboardRequest{Period: "30d"})
				if err != nil || sales.TotalSales != tc.wantRevenue {
					t.Fatalf("%s: dashboard sales = %v (%v), want %v", name, sales.TotalSales, err, tc.wantRevenue)
				}
				if usedSQL := len(reporting.recorded()) > 0; usedSQL != sqlPath {
					t.Fatalf("%s: sales reporting used = %v", name, usedSQL)
				}
			}
		})
	}
}

func TestSaleRowScope(t *testing.T) {
	auth := authztest.RealAuthorizationPort()
	ctx := scopeCtx("cashier")
	if got := saleRowScope(ctx, auth, "c1"); !reflect.DeepEqual(got, map[string]any{"created_by": "u-own"}) {
		t.Fatalf("own role = %v", got)
	}
	anonymous := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	if got := saleRowScope(anonymous, auth, "c1"); got["id"] != noRowsID {
		t.Fatalf("own role without a user = %v, want no rows", got)
	}
	if got := saleRowScope(scopeCtx("manager"), auth, "c1"); got != nil {
		t.Fatalf("manager = %v, want company-wide", got)
	}
	// An entity data scope on Sale (portal customers) applies to the figures.
	if got := saleRowScope(ctx, ownScopeAuth{}, "c1"); !reflect.DeepEqual(got, map[string]any{"created_by": "u-own"}) {
		t.Fatalf("entity scope = %v", got)
	}
}

func TestQueryWidgetData_OwnRecordsSaleWidgets(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale",
		map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "created_by": "u-own", "total": 100.0},
		map[string]any{"id": "s2", "tenant_id": "t1", "company_id": "c1", "created_by": "u-other", "total": 50.0},
	)
	svc := newConfigTestService(t, &errStubPool{}, repo, nil)
	svc.metrics = dashboardrepo.NewPortReaderFrom(newMemSalesReporting(), nil, nil, nil)
	svc.auth = ownTypeAuth{}
	ctx := scopeCtx("cashier")
	query := func(widget string, config map[string]any) (any, error) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "t1", CompanyID: "c1", WidgetTypeKey: widget, Config: config,
		})
		return out.Data, err
	}

	if _, err := query("financial-summary", nil); err == nil {
		t.Fatal("own-records caller got the company financial statement")
	}
	data, err := query("chart-timeseries", map[string]any{"entity": "Sale", "period": "30d"})
	if daily, _ := data.([]map[string]any); err != nil || len(daily) != 1 || daily[0]["value"] != 125.0 {
		t.Fatalf("revenue chart = %v (%v), want the cashier's 125", data, err)
	}
	data, err = query("kpi-metric", map[string]any{"entity": "Sale"})
	if err != nil || data.(map[string]any)["value"] != 1.0 {
		t.Fatalf("sale count widget = %v (%v), want the cashier's 1", data, err)
	}
	data, err = query("entity-list", map[string]any{"entity": "Sale"})
	if rows, _ := data.([]map[string]any); err != nil || len(rows) != 1 || rows[0]["id"] != "s1" {
		t.Fatalf("sale list widget = %v (%v), want only s1", data, err)
	}
}

func TestQueryWidgetData_RevenueChartLimitCoversWholeCompanyDays(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{}, testutil.NewMockEntityRepository(), nil)
	reporting := newMemSalesReporting()
	svc.metrics = dashboardrepo.NewPortReaderFrom(reporting, nil, nil, nil)
	svc.auth = permissiveDashAuth{}
	if _, err := svc.QueryWidgetData(scopeCtx("manager"), types.QueryWidgetDataRequest{
		TenantID: "t1", CompanyID: "c1", WidgetTypeKey: "chart-timeseries",
		Config: map[string]any{"entity": "Sale", "limit": 7.0},
	}); err != nil {
		t.Fatal(err)
	}
	windows := reporting.recorded()
	if len(windows) != 1 {
		t.Fatalf("windows = %v", windows)
	}
	start, end := windows[0].Start.In(windows[0].End.Location()), windows[0].End
	if start.Hour() != 0 || start.Minute() != 0 || start.Second() != 0 {
		t.Fatalf("chart starts at %s, want a midnight", start)
	}
	today := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
	if want := today.AddDate(0, 0, -6); !start.Equal(want) {
		t.Fatalf("chart starts %s, want %s (7 days, today included)", start, want)
	}
}
