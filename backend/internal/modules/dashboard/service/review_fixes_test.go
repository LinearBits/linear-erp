package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type restrictedFieldAuth struct {
	permissiveDashAuth
	denied map[string]bool
}

func (a restrictedFieldAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for k, v := range item {
		if !a.denied[k] {
			out[k] = v
		}
	}
	return out
}

type saleItemAuth struct {
	permissiveDashAuth
	denySaleItem bool
}

func (a saleItemAuth) CheckPermission(_ context.Context, entity, action string) error {
	if a.denySaleItem && strings.EqualFold(entity, "SaleItem") && action == plugincaps.ActionView {
		return apperr.Forbidden("cannot view sale items")
	}
	return nil
}

func (a saleItemAuth) DataScopeType(context.Context, string) string { return "own" }

func (a saleItemAuth) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	if entity == plugincaps.SaleFigures {
		filters["created_by"] = tenant.FromContext(ctx).UserID
	}
	return filters
}

type execCall struct {
	sql  string
	args []any
}

type execRecordTx struct {
	pgx.Tx
	calls *[]execCall
}

func (t *execRecordTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	*t.calls = append(*t.calls, execCall{sql: sql, args: args})
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (t *execRecordTx) Commit(context.Context) error   { return nil }
func (t *execRecordTx) Rollback(context.Context) error { return nil }

type execRecordPool struct {
	errStubPool
	calls []execCall
}

func (p *execRecordPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.calls = append(p.calls, execCall{sql: sql, args: args})
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *execRecordPool) BeginTx(_ context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return &execRecordTx{calls: &p.calls}, nil
}

func TestQueryWidgetData_PivotChartAvgReturnsServerSumAndCount(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	data := queryWidget(t, svc, "pivot-chart", map[string]any{
		"entity": "Invoice", "rows": []any{"payment_status"}, "valueField": "total", "agg": "avg",
	})
	want := map[string]any{"groups": []map[string]any{
		{"key": "overdue", "count": 20.0, "sum": 200.0},
		{"key": "paid", "count": 40.0, "sum": 400.0},
	}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("pivot avg = %#v, want %#v (UI computes sum/count)", data, want)
	}
}

func TestQueryWidgetData_KPIMetricRejectsRestrictedPayloadAndNonNumericFields(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	svc.auth = restrictedFieldAuth{denied: map[string]bool{"cost_price": true}}
	ctx := adminCtx(t)

	_, err := svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
		"field": "cost_price", "agg": "sum",
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("restricted field err = %v, want 403 Forbidden", err)
	}

	for _, bad := range []string{"raw_payload", "metadata", "bad field"} {
		_, err = svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
			"field": bad, "agg": "sum",
		})
		if apperr.HTTPStatus(err) != 400 {
			t.Fatalf("unsafe field %q err = %v (status %d), want 400", bad, err, apperr.HTTPStatus(err))
		}
	}

	_, err = svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
		"field": "payment_status", "agg": "sum",
	})
	if apperr.HTTPStatus(err) != 400 {
		t.Fatalf("non-numeric field sum err = %v (status %d), want 400", err, apperr.HTTPStatus(err))
	}

	res, err := svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
		"field": "payment_status", "agg": "count",
	})
	if err != nil {
		t.Fatalf("count on text field failed: %v", err)
	}
	if got := res.Data.(map[string]any)["value"]; got != 60.0 {
		t.Fatalf("count value = %v, want 60.0", got)
	}
}

func TestDefaultConfigService_MutationsBindSessionUserID(t *testing.T) {
	pool := &execRecordPool{}
	svc := newConfigTestService(t, pool, nil, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "session-user", Role: "tenant_admin",
	})

	if _, err := svc.SaveDashboardTemplate(ctx, types.SaveDashboardTemplateRequest{
		TenantID: "tenant-test", CompanyID: "company-test", DashboardKey: "home", Label: "Home", UserID: "spoofed-user",
	}); err != nil {
		t.Fatalf("SaveDashboardTemplate: %v", err)
	}
	if _, err := svc.SaveWidgetInstance(ctx, types.SaveWidgetInstanceRequest{
		TenantID: "tenant-test", CompanyID: "company-test", DashboardKey: "home", WidgetTypeKey: "kpi-metric", Title: "Rev", UserID: "spoofed-user",
	}); err != nil {
		t.Fatalf("SaveWidgetInstance: %v", err)
	}
	if _, err := svc.AssignDashboardToRole(ctx, types.AssignDashboardToRoleRequest{
		TenantID: "tenant-test", CompanyID: "company-test", DashboardKey: "home", RoleID: "role-1", IsDefault: true, UserID: "spoofed-user",
	}); err != nil {
		t.Fatalf("AssignDashboardToRole: %v", err)
	}

	if len(pool.calls) == 0 {
		t.Fatal("expected recorded SQL executions")
	}
	sawSession := 0
	for _, c := range pool.calls {
		for _, arg := range c.args {
			s := fmt.Sprint(arg)
			if s == "spoofed-user" {
				t.Fatalf("spoofed request user_id persisted in SQL %q: %v", c.sql, c.args)
			}
			if s == "session-user" {
				sawSession++
			}
		}
	}
	if sawSession < 3 {
		t.Fatalf("expected session-user bound across all 3 mutations, saw %d across %d calls", sawSession, len(pool.calls))
	}
}

func TestQueryWidgetData_SaleItemChecksPermissionAndOwnSaleScope(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("SaleItem",
		map[string]any{"id": "si-1", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own", "total": 25.0},
		map[string]any{"id": "si-2", "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-other", "total": 99.0},
	)
	svc := totalsService(t, repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-own", Role: "staff",
	})

	svc.auth = saleItemAuth{denySaleItem: true}
	_, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: "kpi-metric",
		Config: map[string]any{"entity": "SaleItem", "field": "total", "agg": "sum"},
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("denied SaleItem query err = %v, want 403", err)
	}

	svc.auth = saleItemAuth{denySaleItem: false}
	res, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: "kpi-metric",
		Config: map[string]any{"entity": "SaleItem", "field": "total", "agg": "sum"},
	})
	if err != nil {
		t.Fatalf("permitted SaleItem query: %v", err)
	}
	if got := res.Data.(map[string]any)["value"]; got != 25.0 {
		t.Fatalf("own SaleItem sum = %v, want 25.0 (u-other row excluded)", got)
	}
}
