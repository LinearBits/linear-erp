//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	dashboardservice "github.com/LinearBits/linear-erp/internal/modules/dashboard/service"
	dashboardtypes "github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Every custom widget on sale totals shows the revenue the dashboard shows:
// voided and unfinished sales are no revenue, and refunds come off it.
func TestCustomSaleWidgetsAgreeOnRevenue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	entitywire.ManifestEntities([]pluginkit.Manifest{
		pluginkit.New("dashboard_widget_revenue_it").Title("Dashboard widget revenue IT").
			Entity("sale", "sales").
			Entity("invoice", "invoices").
			EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped).
			Build(),
	})
	tenantID, companyID, customerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Widget Revenue Tenant", "Widget Revenue Co")
	t.Cleanup(func() {
		for _, table := range []string{"returns", "sales", "registers", "invoices", "customers"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err, sql)
	}
	now := time.Now().UTC().Add(-time.Second)
	exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $1, 'Till')`, companyID, tenantID)
	sale := func(status string, total float64, at time.Time) string {
		id := uuid.NewString()
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, created_at, voided, voided_at, items)
			VALUES ($1, $2, $3, $3, 'USD', $4, $5, $6, $6, $4 = 'voided', CASE WHEN $4 = 'voided' THEN $6::timestamptz END,
				'[{"product_id":"p","quantity":10}]')`, id, tenantID, companyID, status, total, at)
		return id
	}
	refund := func(saleID string, total float64) {
		exec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, items)
			VALUES ($1, $2, $3, $4, 'completed', $5, 0, 0, $5, $6, $6, '[{"product_id":"p","quantity_returned":1}]')`,
			uuid.NewString(), tenantID, companyID, saleID, total, now)
	}
	sale("completed", 100, now)
	sale("voided", 1000, now)
	sale("pending", 500, now)
	refund(sale("partially_refunded", 60, now), 20)
	refund(sale("partially_refunded", 70, now.AddDate(0, -3, 0)), 10)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Buyer')`, customerID, tenantID, companyID)
	for status, total := range map[string]float64{"sent": 40, "voided": 900, "cancelled": 700} {
		exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, status, currency, total, amount_paid, balance_due, invoice_date, issued_at)
			VALUES ($1, $2, $3, $4, $1, $5, 'USD', $6, 0, $6, $7, $7)`, uuid.NewString(), tenantID, companyID, customerID, status, total, now)
	}

	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	registry.Register(plugincaps.CapSalesReporting, salesrepo.NewReportingPort(pool))
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: registry, DB: pool,
	})
	svc := dashboardservice.NewConfigService(deps, dashboardservice.NewService(deps))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "admin"})
	query := func(widget string, config m) any {
		t.Helper()
		out, err := svc.QueryWidgetData(scoped, dashboardtypes.QueryWidgetDataRequest{WidgetTypeKey: widget, Config: config})
		require.NoError(t, err, widget)
		return out.Data
	}
	points := func(data any) (sum float64) {
		for _, point := range data.([]map[string]any) {
			sum += point["value"].(float64)
		}
		return sum
	}
	groups := func(data any, figure string) map[string]float64 {
		out := map[string]float64{}
		for _, group := range data.(map[string]any)["groups"].([]map[string]any) {
			out[group["key"].(string)] = group[figure].(float64)
		}
		return out
	}

	// 100 + 60 sold less 20 + 10 refunded, over two sales.
	for agg, want := range map[string]float64{"sum": 130, "count": 2, "avg": 65} {
		require.Equal(t, map[string]any{"value": want}, query("kpi-metric", m{"entity": "Sale", "field": "total", "agg": agg, "period": "30d"}), "kpi %s", agg)
		require.InDelta(t, want, points(query("chart-timeseries", m{"entity": "Sale", "dateField": "sale_date", "valueField": "total", "agg": agg, "period": "30d"})), 1e-9, "series %s", agg)
	}
	require.Equal(t, map[string]any{"count": int64(2), "sums": map[string]any{"total": 130.0}}, query("kpi-grid", m{
		"entity": "Sale", "period": "30d", "metrics": []any{m{"field": "total", "agg": "sum"}, m{"field": "__count__", "agg": "count"}},
	}))
	byStatus := m{"entity": "Sale", "field": "total", "valueField": "total", "agg": "sum", "period": "30d"}
	require.Equal(t, map[string]float64{"completed": 100, "partially_refunded": 30}, groups(query("pivot-chart", byStatus), "sum"))
	byTill := m{"entity": "Sale", "rows": []any{"register_id"}, "valueField": "total", "agg": "sum", "period": "30d"}
	require.Equal(t, map[string]float64{companyID: 130}, groups(query("pivot-chart", byTill), "sum"))
	require.Equal(t, map[string]float64{companyID: 2}, groups(query("pivot-chart", byTill), "count"))

	// How many sales stand in each status is what a count by status asks.
	require.Equal(t, map[string]float64{"completed": 1, "partially_refunded": 1, "pending": 1, "voided": 1},
		groups(query("pivot-chart", m{"entity": "Sale", "field": "__count__", "agg": "count", "period": "30d"}), "count"))

	// Narrowed by a filter the figure is what those sales charged.
	require.Equal(t, map[string]any{"value": 160.0}, query("kpi-metric", m{
		"entity": "Sale", "field": "total", "agg": "sum", "period": "30d", "filters": m{"register_id": companyID},
	}))
	require.Equal(t, map[string]any{"value": 1000.0}, query("kpi-metric", m{
		"entity": "Sale", "field": "total", "agg": "sum", "period": "30d", "filters": m{"status": "voided"},
	}))

	// Voided and cancelled documents of any kind are not added up.
	require.Equal(t, map[string]any{"value": 40.0}, query("kpi-metric", m{"entity": "Invoice", "field": "total", "agg": "sum"}))
	require.Equal(t, map[string]any{"count": int64(1), "sums": map[string]any{"total": 40.0}}, query("kpi-grid", m{
		"entity": "Invoice", "metrics": []any{m{"field": "total", "agg": "sum"}},
	}))
}
