package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type permissiveDashAuth struct{}

func (permissiveDashAuth) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (permissiveDashAuth) CheckPermission(_ context.Context, _, _ string) error { return nil }
func (permissiveDashAuth) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (permissiveDashAuth) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (permissiveDashAuth) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (permissiveDashAuth) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (permissiveDashAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (permissiveDashAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

type denyDashAuth struct{ denyEntity string }

func (d denyDashAuth) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (d denyDashAuth) CheckPermission(_ context.Context, entity, _ string) error {
	if entity == d.denyEntity {
		return errors.New("denied")
	}
	return nil
}
func (d denyDashAuth) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	if err := d.CheckPermission(ctx, resource, action); err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{}, nil
}
func (d denyDashAuth) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (d denyDashAuth) PassesDataScope(context.Context, string, map[string]any) bool { return true }
func (d denyDashAuth) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (d denyDashAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (d denyDashAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

type stubReportsPort struct {
	data map[string]any
	err  error
}

func (s stubReportsPort) GenerateStatement(_ context.Context, _ plugincaps.FinancialStatementRequest) (*plugincaps.FinancialStatementResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &plugincaps.FinancialStatementResponse{Data: s.data}, nil
}
func (stubReportsPort) GenerateAgingReport(context.Context, plugincaps.AgingReportRequest) (*plugincaps.AgingReportResponse, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (stubReportsPort) GenerateInventoryValuation(context.Context, plugincaps.InventoryValuationRequest) (*plugincaps.InventoryValuationResponse, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (stubReportsPort) GenerateTransactionReport(context.Context, plugincaps.TransactionReportRequest) (*plugincaps.TransactionReportResponse, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}

type stubDashSvcForConfig struct {
	kpi  types.KPIMetricsResponse
	data types.DashboardDataResponse
	err  error
}

func (s stubDashSvcForConfig) GetDashboardData(_ context.Context, _ types.DashboardRequest) (types.DashboardDataResponse, error) {
	if s.err != nil {
		return types.DashboardDataResponse{}, s.err
	}
	return s.data, nil
}
func (s stubDashSvcForConfig) GetDashboardSales(_ context.Context, _ types.DashboardRequest) (types.DashboardSalesResponse, error) {
	return types.DashboardSalesResponse{}, s.err
}
func (s stubDashSvcForConfig) GetKPIMetrics(_ context.Context, _ types.DashboardRequest) (types.KPIMetricsResponse, error) {
	if s.err != nil {
		return types.KPIMetricsResponse{}, s.err
	}
	return s.kpi, nil
}
func (s stubDashSvcForConfig) GetTopProducts(_ context.Context, _ types.DashboardRequest) (types.TopProductsResponse, error) {
	return types.TopProductsResponse{}, s.err
}
func (s stubDashSvcForConfig) GetShopDashboard(_ context.Context, _ types.ShopDashboardRequest) (types.ShopDashboardResponse, error) {
	return types.ShopDashboardResponse{}, nil
}

func (s stubDashSvcForConfig) GetSalesAnalytics(_ context.Context, _ types.SalesAnalyticsRequest) (types.SalesAnalyticsResponse, error) {
	return types.SalesAnalyticsResponse{}, s.err
}

type errStubPool struct {
	queryErr error
	execErr  error
}

func (p *errStubPool) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, p.queryErr
}
func (p *errStubPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return errRow{err: p.queryErr}
}
func (p *errStubPool) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), p.execErr
}
func (p *errStubPool) Begin(_ context.Context) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}
func (p *errStubPool) BeginTx(_ context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}

type errRow struct{ err error }

func (e errRow) Scan(...any) error { return e.err }

var _ db.Pool = (*errStubPool)(nil)

func adminCtx(t *testing.T) context.Context {
	t.Helper()
	return testutil.AdminContext(t)
}

func newConfigTestService(t *testing.T, pool db.Pool, repo *testutil.MockEntityRepository, dash types.Service) *DefaultConfigService {
	t.Helper()
	if repo == nil {
		repo = testutil.NewMockEntityRepository()
	}
	reg := pluginkit.NewServiceRegistry()
	crudPort := crud.NewCRUDPort(repo)
	if dash == nil {
		dash = NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg}))
	}
	return &DefaultConfigService{
		deps:        depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg, DB: pool}),
		svc:         dash,
		crudPort:    crudPort,
		reportsPort: stubReportsPort{data: map[string]any{"net_income": 500}},
		auth:        permissiveDashAuth{},
		repo:        repository.New(pool),
		metrics:     repository.NewPortReaderFrom(nil, nil, nil, nil),
	}
}

func TestNewConfigService(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg})
	svc := NewConfigService(deps, NewService(deps))
	if svc == nil {
		t.Fatal("expected config service")
	}
}

func TestDefaultConfigService_ListDashboardTemplates_RepoError(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{queryErr: errors.New("db down")}, nil, nil)
	_, err := svc.ListDashboardTemplates(adminCtx(t), types.ListDashboardTemplatesRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
	})
	if err == nil {
		t.Fatal("expected repo error")
	}
}

func TestDefaultConfigService_SaveDashboardTemplate(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		svc := newConfigTestService(t, nil, nil, nil)
		_, err := svc.SaveDashboardTemplate(adminCtx(t), types.SaveDashboardTemplateRequest{TenantID: "t1"})
		if err == nil {
			t.Fatal("expected validation error")
		}
	})
	t.Run("repo error", func(t *testing.T) {
		svc := newConfigTestService(t, &errStubPool{execErr: errors.New("exec failed")}, nil, nil)
		_, err := svc.SaveDashboardTemplate(adminCtx(t), types.SaveDashboardTemplateRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			DashboardKey: "admin_default", Label: "Admin",
		})
		if err == nil {
			t.Fatal("expected exec error")
		}
	})
}

func TestDefaultConfigService_SaveWidgetInstance(t *testing.T) {
	t.Run("validation", func(t *testing.T) {
		svc := newConfigTestService(t, nil, nil, nil)
		_, err := svc.SaveWidgetInstance(adminCtx(t), types.SaveWidgetInstanceRequest{TenantID: "t1"})
		if err == nil {
			t.Fatal("expected validation error")
		}
	})
	t.Run("repo error", func(t *testing.T) {
		svc := newConfigTestService(t, &errStubPool{execErr: errors.New("exec failed")}, nil, nil)
		_, err := svc.SaveWidgetInstance(adminCtx(t), types.SaveWidgetInstanceRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			DashboardKey: "admin_default", WidgetTypeKey: "kpi-metric", Title: "Revenue",
			Config: map[string]any{"entity": "Sale"},
		})
		if err == nil {
			t.Fatal("expected exec error")
		}
	})
}

func TestDefaultConfigService_DeleteWidgetInstance(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{execErr: errors.New("exec failed")}, nil, nil)
	_, err := svc.DeleteWidgetInstance(adminCtx(t), types.DeleteWidgetInstanceRequest{
		TenantID: "tenant-test", ID: "w1",
	})
	if err == nil {
		t.Fatal("expected delete error")
	}

	svc2 := newConfigTestService(t, nil, nil, nil)
	_, err = svc2.DeleteWidgetInstance(adminCtx(t), types.DeleteWidgetInstanceRequest{TenantID: "t1"})
	if err == nil {
		t.Fatal("expected validation error for missing id")
	}
}

func TestDefaultConfigService_ListWidgetInstances(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{queryErr: errors.New("query failed")}, nil, nil)
	_, err := svc.ListWidgetInstances(adminCtx(t), types.ListWidgetInstancesRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
	})
	if err == nil {
		t.Fatal("expected list error")
	}
}

func TestDefaultConfigService_ResolveDashboardForUser(t *testing.T) {
	svc := newConfigTestService(t, nil, nil, nil)
	_, err := svc.ResolveDashboardForUser(adminCtx(t), types.ResolveDashboardRequest{TenantID: "t1"})
	if err == nil {
		t.Fatal("expected validation error")
	}

	svc2 := newConfigTestService(t, &errStubPool{queryErr: errors.New("resolve failed")}, nil, nil)
	_, err = svc2.ResolveDashboardForUser(adminCtx(t), types.ResolveDashboardRequest{
		TenantID: "tenant-test", CompanyID: "company-test", DashboardKey: "admin_default",
	})
	if err == nil {
		t.Fatal("expected resolve error")
	}
}

func TestDefaultConfigService_AssignDashboardToRole_SuccessPath(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{execErr: errors.New("tx failed")}, nil, nil)
	_, err := svc.AssignDashboardToRole(adminCtx(t), types.AssignDashboardToRoleRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		DashboardKey: "admin_default", RoleID: "role-admin",
	})
	if err == nil {
		t.Fatal("expected assign error from stub pool")
	}
}

func TestDefaultConfigService_QueryWidgetData(t *testing.T) {
	ctx := adminCtx(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "tenant-test", "company_id": "company-test", "total": 100.0,
	})
	repo.Seed("Product", map[string]any{
		"id": "p1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Widget", "status": "active",
	})

	dash := stubDashSvcForConfig{
		kpi:  types.KPIMetricsResponse{Revenue: 900, OrdersCount: 4, AverageOrder: 225, Growth: 10},
		data: types.DashboardDataResponse{Metrics: map[string]any{"total_customers": 12, "low_stock_count": int64(14)}, StockAlerts: []map[string]any{{"id": "p-low"}}},
	}
	svc := newConfigTestService(t, nil, repo, dash)
	svc.metrics = repository.NewPortReaderFrom(newMemSalesReporting(), nil, nil, nil)

	t.Run("financial-summary", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "financial-summary",
			Config:        map[string]any{"report_type": "profit_loss", "period": "7d"},
		})
		data, _ := out.Data.(map[string]any)
		if err != nil || data["net_income"] != 500 {
			t.Fatalf("out=%+v err=%v", out.Data, err)
		}
	})

	t.Run("kpi-metric count", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "kpi-metric",
			Config:        map[string]any{"entity": "Sale", "period": "30d", "agg": "count"},
		})
		data, _ := out.Data.(map[string]any)
		if err != nil || data["value"] == nil {
			t.Fatalf("out=%+v err=%v", out.Data, err)
		}
	})

	t.Run("kpi-metric sum", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "kpi-metric",
			Config:        map[string]any{"entity": "Sale", "field": "total", "agg": "sum"},
		})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := out.Data.(map[string]any)
		if data["value"].(float64) < 1 {
			t.Fatalf("value=%v", data["value"])
		}
	})

	t.Run("report-snapshot", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "report-snapshot",
			Config:        map[string]any{"period": "30d"},
		})
		data, _ := out.Data.(map[string]any)
		if err != nil || data["revenue"] != 900.0 {
			t.Fatalf("out=%+v err=%v", out.Data, err)
		}
		// The low-stock figure is the count, not the size of the alert sample.
		if data["low_stock"] != 14 {
			t.Fatalf("low_stock = %v, want 14", data["low_stock"])
		}
	})

	t.Run("entity-list", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "entity-list",
			Config: map[string]any{
				"entity": "Product",
				"filters": map[string]any{
					"status": "active", "_bad": true, "bad.key": "x",
				},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		rows, ok := out.Data.([]map[string]any)
		if !ok || len(rows) < 1 {
			t.Fatalf("out=%T %+v", out.Data, out.Data)
		}
	})

	t.Run("chart-timeseries of filtered sales answers a series", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test",
			WidgetTypeKey: "chart-timeseries",
			Config:        map[string]any{"entity": "Sale", "limit": 5.0, "filters": map[string]any{"status": "completed"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := out.Data.([]map[string]any); !ok {
			t.Fatalf("expected a series, got %T", out.Data)
		}
	})

	t.Run("unknown widget", func(t *testing.T) {
		out, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{WidgetTypeKey: "custom-unknown"})
		if err != nil || out.Data == nil {
			t.Fatalf("out=%+v err=%v", out, err)
		}
	})

	t.Run("unsafe entity", func(t *testing.T) {
		_, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", WidgetTypeKey: "entity-list",
			Config: map[string]any{"entity": "Employee"},
		})
		if err == nil {
			t.Fatal("expected unsafe entity error")
		}
	})

	t.Run("missing entity", func(t *testing.T) {
		_, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
			TenantID: "tenant-test", WidgetTypeKey: "entity-list", Config: map[string]any{},
		})
		if err == nil {
			t.Fatal("expected missing entity error")
		}
	})
}

func TestDefaultConfigService_QueryWidgetsData(t *testing.T) {
	ctx := adminCtx(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "tenant-test", "company_id": "company-test", "total": 100.0,
	})
	svc := newConfigTestService(t, nil, repo, stubDashSvcForConfig{})
	out, err := svc.QueryWidgetsData(ctx, types.QueryWidgetsDataRequest{
		TenantID:  "tenant-test",
		CompanyID: "company-test",
		Widgets: []types.QueryWidgetDataRequest{
			{WidgetTypeKey: "kpi-metric", Config: map[string]any{"entity": "Sale", "agg": "count"}},
			{WidgetTypeKey: "entity-list", Config: map[string]any{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 2 {
		t.Fatalf("results = %d, want 2", len(out.Results))
	}
	if out.Results[0].Error != "" || out.Results[0].Data == nil {
		t.Fatalf("count widget = %+v", out.Results[0])
	}
	if out.Results[1].Error == "" {
		t.Fatal("expected missing-entity error on second widget")
	}
	if strings.Contains(out.Results[1].Error, "sql:") || strings.Contains(out.Results[1].Error, "pq:") {
		t.Fatalf("batch error leaked internals: %q", out.Results[1].Error)
	}
	tooMany := make([]types.QueryWidgetDataRequest, maxWidgetDataBatch+1)
	if _, err := svc.QueryWidgetsData(ctx, types.QueryWidgetsDataRequest{Widgets: tooMany}); err == nil {
		t.Fatal("expected batch size validation error")
	}
}

func TestDefaultConfigService_QueryWidgetData_AuthDenied(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := newConfigTestService(t, nil, repo, nil)
	svc.auth = denyDashAuth{denyEntity: "Invoice"}
	_, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "kpi-metric",
		Config:        map[string]any{"entity": "Invoice"},
	})
	if err == nil {
		t.Fatal("expected auth error")
	}
}

func TestApplyWidgetPeriodFilter(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Asia/Tokyo"})
	svc := newConfigTestService(t, nil, repo, nil)
	ctx := adminCtx(t)
	cols := svc.widgetColumns(ctx, "Invoice")
	filters := map[string]any{}
	if err := svc.applyWidgetPeriodFilter(ctx, "company-test", filters, map[string]any{"period": "7d", "dateField": "created_at"}, cols); err != nil || filters["created_at"] == nil {
		t.Fatalf("expected created_at filter: %v, %v", filters, err)
	}
	filters2 := map[string]any{}
	err := svc.applyWidgetPeriodFilter(ctx, "company-test", filters2, map[string]any{"period": "30d", "dateField": "created_at) OR (1=1"}, cols)
	if !apperr.IsBadRequest(err) || len(filters2) != 0 {
		t.Fatalf("an unsafe date field must be refused and not become a filter: %v, %v", filters2, err)
	}

	// "today" starts at the company's midnight (15:00 UTC for Tokyo), not at
	// midnight UTC.
	today := map[string]any{}
	if err := svc.applyWidgetPeriodFilter(ctx, "company-test", today, map[string]any{"period": "today"}, cols); err != nil {
		t.Fatal(err)
	}
	start, _ := today["created_at"].(map[string]any)["$gte"].(time.Time)
	if start.IsZero() || start.UTC().Hour() != 15 || start.UTC().Minute() != 0 || time.Since(start) >= 24*time.Hour {
		t.Fatalf("today starts at %v, want the last midnight in Asia/Tokyo", start)
	}
}

// The financial summary's window ends today on the company's calendar: a
// journal's date is the company's accounting day.
func TestQueryWidgetData_FinancialSummaryUsesCompanyCalendar(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Pacific/Kiritimati"})
	svc := newConfigTestService(t, nil, repo, nil)
	reports := &recordingReportsPort{}
	svc.reportsPort = reports
	if _, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: "financial-summary",
		Config: map[string]any{"period": "7d"},
	}); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Pacific/Kiritimati")
	now := time.Now().In(loc)
	if got, want := reports.req.PeriodEnd.Format(time.DateOnly), now.Format(time.DateOnly); got != want {
		t.Fatalf("period end = %s, want the company's today %s", got, want)
	}
	if got, want := reports.req.PeriodStart.Format(time.DateOnly), now.AddDate(0, 0, -6).Format(time.DateOnly); got != want {
		t.Fatalf("period start = %s, want %s", got, want)
	}
}

// recordingReportsPort records the statement request.
type recordingReportsPort struct {
	stubReportsPort
	req plugincaps.FinancialStatementRequest
}

func (r *recordingReportsPort) GenerateStatement(_ context.Context, req plugincaps.FinancialStatementRequest) (*plugincaps.FinancialStatementResponse, error) {
	r.req = req
	return &plugincaps.FinancialStatementResponse{Data: map[string]any{}}, nil
}

func TestDefaultService_GetTopProducts_WithRankingRepo(t *testing.T) {
	pool := &errStubPool{queryErr: errors.New("no data")}
	reg := pluginkit.NewServiceRegistry()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()), Registry: reg, DB: pool})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	_, err := svc.GetTopProducts(ctx, types.DashboardRequest{Limit: 5})
	if err == nil {
		t.Fatal("expected ranking repo error")
	}
}

func TestDefaultService_GetDashboardSales_WithLowStockRepo(t *testing.T) {
	pool := &errStubPool{queryErr: errors.New("period sales failed")}
	reg := pluginkit.NewServiceRegistry()
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubDashboardRepo{}), Registry: reg, DB: pool}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	_, err := svc.GetDashboardSales(ctx, types.DashboardRequest{Period: "7d"})
	if err == nil {
		t.Fatal("expected period sales error")
	}
}

func TestNormalizeDashboardPeriod(t *testing.T) {
	if got := normalizeDashboardPeriod("7D"); got != "7d" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeDashboardPeriod(""); got != "30d" {
		t.Fatalf("got %q", got)
	}
}

func TestGetPeriodRange(t *testing.T) {
	start, end, prevStart, prevEnd := getPeriodRange("90d", time.UTC)
	if !end.After(start) || !prevEnd.After(prevStart) {
		t.Fatalf("ranges invalid: start=%v end=%v prevStart=%v prevEnd=%v", start, end, prevStart, prevEnd)
	}
	_, _, _, _ = getPeriodRange("1y", time.UTC)
	_, _, _, _ = getPeriodRange("unknown", time.UTC)
}

func TestPeriodRangeUsesCompanyCalendarAcrossDST(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.March, 10, 15, 30, 0, 0, newYork)
	start, end, prevStart, prevEnd := periodRangeAt("7d", now)
	for i, got := range []time.Time{start, end, prevStart, prevEnd} {
		want := []string{"2026-03-04 00:00 -0500", "2026-03-10 15:30 -0400", "2026-02-25 00:00 -0500", "2026-03-03 15:30 -0500"}[i]
		if got := got.Format("2006-01-02 15:04 -0700"); got != want {
			t.Errorf("window boundary %d = %s, want %s", i, got, want)
		}
	}
}

// "today" is the company's calendar day so far, compared with the same
// stretch of yesterday.
func TestGetPeriodRange_TodayIsCompanyDay(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	start, end, prevStart, prevEnd := getPeriodRange("today", cairo)
	local := start.In(cairo)
	if local.Hour() != 0 || local.Minute() != 0 {
		t.Fatalf("today should start at company midnight, got %v", local)
	}
	if end.Before(start) || end.Sub(start) > 24*time.Hour {
		t.Fatalf("today window wrong: %v..%v", start, end)
	}
	if !prevStart.Equal(start.AddDate(0, 0, -1)) || prevEnd.Sub(prevStart) != end.Sub(start) {
		t.Fatalf("previous window wrong: %v..%v", prevStart, prevEnd)
	}
	if got := normalizeDashboardPeriod("Today"); got != "today" {
		t.Fatalf("normalize today = %q", got)
	}
}

func TestAnalyticsDays(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 9, 28, 15, 0, 0, 0, loc)
	from, to, err := analyticsDays(types.SalesAnalyticsRequest{}, now, loc)
	if err != nil || to.Format(time.DateOnly) != "2026-09-28" || from.Format(time.DateOnly) != "2026-08-30" {
		t.Fatalf("default window = %v..%v (%v)", from, to, err)
	}
	if _, _, err := analyticsDays(types.SalesAnalyticsRequest{DateFrom: "2026-09-10", DateTo: "2026-09-01"}, now, loc); err == nil {
		t.Fatal("from after to must fail")
	}
	if _, _, err := analyticsDays(types.SalesAnalyticsRequest{DateFrom: "2024-01-01", DateTo: "2026-01-01"}, now, loc); err == nil {
		t.Fatal("a two-year window must fail")
	}
	if _, _, err := analyticsDays(types.SalesAnalyticsRequest{DateFrom: "28/09/2026"}, now, loc); err == nil {
		t.Fatal("a bad date must fail")
	}
}

func TestQueryEntityAggregate_Avg(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "tenant-test", "company_id": "company-test", "total": 200.0,
	})
	svc := newConfigTestService(t, nil, repo, nil)
	svc.metrics = repository.NewPortReaderFrom(newMemSalesReporting(), nil, nil, nil)
	out, err := svc.queryEntityAggregate(adminCtx(t), "tenant-test", "company-test", "Sale", map[string]any{
		"field": "total", "agg": "avg",
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := out.Data.(map[string]any)
	if data["value"].(float64) <= 0 {
		t.Fatalf("value=%v", data["value"])
	}
}

func TestQueryReportSnapshot_ServiceError(t *testing.T) {
	svc := newConfigTestService(t, nil, testutil.NewMockEntityRepository(), stubDashSvcForConfig{err: errors.New("kpi failed")})
	_, err := svc.queryReportSnapshot(adminCtx(t), "t1", "c1", "30d")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDefaultConfigService_QueryWidgetData_FinancialSummaryError(t *testing.T) {
	svc := newConfigTestService(t, nil, testutil.NewMockEntityRepository(), nil)
	svc.reportsPort = stubReportsPort{err: errors.New("report failed")}
	_, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "financial-summary",
	})
	if err == nil {
		t.Fatal("expected reports error")
	}
}

func TestDefaultConfigService_SaveWidgetInstance_JSONMarshal(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{execErr: errors.New("exec")}, nil, nil)
	_, err := svc.SaveWidgetInstance(adminCtx(t), types.SaveWidgetInstanceRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		DashboardKey: "admin_default", WidgetTypeKey: "kpi-metric", Title: "Revenue",
		Config:    map[string]any{"entity": "Sale"},
		DrillDown: map[string]any{"route": "/sales"},
	})
	if err == nil {
		t.Fatal("expected exec error")
	}
}

func TestDefaultConfigService_AssignDashboardToRole_DefaultLabel(t *testing.T) {
	svc := newConfigTestService(t, &errStubPool{execErr: errors.New("tx")}, nil, nil)
	_, err := svc.AssignDashboardToRole(adminCtx(t), types.AssignDashboardToRoleRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		DashboardKey: "admin_default", RoleID: "cashier",
	})
	if err == nil {
		t.Fatal("expected tx error")
	}
}

func TestDefaultConfigService_kpiGridWidget(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "c1", "tenant_id": "tenant-test", "company_id": "company-test", "name": "Acme",
	})
	svc := newConfigTestService(t, nil, repo, nil)
	out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "kpi-grid",
		Config:        map[string]any{"entity": "Customer"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Data == nil {
		t.Fatal("expected list data")
	}
}

func TestDefaultConfigService_pivotChartWidget(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Invoice", map[string]any{
		"id": "i1", "tenant_id": "tenant-test", "company_id": "company-test", "total": 50.0,
	})
	svc := newConfigTestService(t, nil, repo, nil)
	_, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "pivot-chart",
		Config:        map[string]any{"entity": "Invoice", "period": "7d"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDefaultConfigService_alertListWidget(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("StockLevel", map[string]any{
		"id": "sl1", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "p1",
	})
	svc := newConfigTestService(t, nil, repo, nil)
	_, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "alert-list",
		Config:        map[string]any{"entity": "StockLevel"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A failed revenue query is an error, not a list of raw sales in its place.
func TestDefaultConfigService_SalesTimeseriesRevenueQueryError(t *testing.T) {
	pool := &errStubPool{queryErr: errors.New("query failed")}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "tenant-test", "company_id": "company-test",
	})
	svc := newConfigTestService(t, pool, repo, nil)
	failing := newMemSalesReporting()
	failing.fail = true
	svc.metrics = repository.NewPortReaderFrom(failing, nil, nil, nil)
	out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test",
		WidgetTypeKey: "chart-timeseries",
		Config:        map[string]any{"entity": "Sale"},
	})
	if err == nil {
		t.Fatalf("expected the revenue query error, got %+v", out.Data)
	}
}

func TestCountEntityTotal_countsWithinTheFilters(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c2"})
	ctx := context.Background()

	total, err := countEntityTotal(ctx, crud.NewCRUDPort(repo), "Product", map[string]any{"tenant_id": "t1", "company_id": "c1"})
	if err != nil || total != 1 {
		t.Fatalf("countEntityTotal total=%d err=%v, want 1", total, err)
	}
}

func TestWidgetConfigJSONRoundTrip(t *testing.T) {
	raw, err := json.Marshal(map[string]any{"entity": "Sale"})
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back["entity"] != "Sale" {
		t.Fatalf("back=%+v", back)
	}
	_ = time.Now()
}
