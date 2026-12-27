package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// hiddenCostAuth is a role limited to its own rows that may not read
// cost_price, in a row or inside a row's payload.
type hiddenCostAuth struct{ ownScopeAuth }

func (hiddenCostAuth) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range item {
		if nested, ok := v.(map[string]any); ok {
			kept := map[string]any{}
			for nk, nv := range nested {
				if nk != "cost_price" {
					kept[nk] = nv
				}
			}
			v = kept
		}
		if k != "cost_price" {
			out[k] = v
		}
	}
	return out
}

const hiddenCost = 7331.5

func hiddenCostProducts() *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	for i := range 3 {
		repo.Seed("Product", map[string]any{
			"id": fmt.Sprintf("p%d", i), "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own",
			"name": "Tea", "status": "active", "total": 2.0, "cost_price": hiddenCost, "created_at": "2026-03-01T09:00:00Z",
			"raw_payload": map[string]any{"name": "Tea", "cost_price": hiddenCost},
			"metadata":    map[string]any{"cost_price": hiddenCost},
		})
	}
	return repo
}

// A role that may not read cost_price gets no cost out of a widget, whichever
// column the config names to group, add up, date, filter or sort by. A group
// key comes back as stored, so a payload column is never grouped by.
func TestQueryWidgetData_NamedColumnsNeverReturnHiddenValues(t *testing.T) {
	svc := totalsService(t, hiddenCostProducts())
	svc.auth = hiddenCostAuth{}
	query := func(widget string, config map[string]any) (any, error) {
		config["entity"] = "Product"
		out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
			TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: widget, Config: config,
		})
		return out.Data, err
	}
	sum := func(field string) []any { return []any{map[string]any{"field": field, "agg": "sum"}} }

	byStatus := map[string]any{"groups": []map[string]any{{"key": "active", "count": 3.0, "sum": 0.0}}}
	for name, tc := range map[string]struct {
		widget string
		config map[string]any
		want   any
	}{
		"pivot grouped by the payload":      {"pivot-chart", map[string]any{"rows": []any{"raw_payload"}}, byStatus},
		"pivot grouped by metadata":         {"pivot-chart", map[string]any{"group_by": "metadata"}, byStatus},
		"pivot grouped by an array":         {"pivot-chart", map[string]any{"rows": []any{"tags"}}, byStatus},
		"pivot grouped by the hidden field": {"pivot-chart", map[string]any{"rows": []any{"cost_price"}}, byStatus},
		"pivot adding up the hidden field":  {"pivot-chart", map[string]any{"rows": []any{"status"}, "valueField": "cost_price", "agg": "sum"}, byStatus},
		"pivot adding up the payload":       {"pivot-chart", map[string]any{"rows": []any{"status"}, "valueField": "raw_payload", "agg": "sum"}, byStatus},
		"kpi grid adding up the hidden field": {
			"kpi-grid", map[string]any{"metrics": append(sum("cost_price"), sum("raw_payload")...)},
			map[string]any{"count": int64(3), "sums": map[string]any{}},
		},
		"series adding up the hidden field": {
			"chart-timeseries", map[string]any{"valueField": "cost_price"},
			[]map[string]any{{"date": "2026-03-01", "value": 0.0, "count": 3.0}},
		},
		"list sorted by the payload": {"entity-list", map[string]any{"sort": "-raw_payload", "columns": []any{"name"}}, nil},
		"alert list":                 {"alert-list", map[string]any{"alert_values": []any{"ACTIVE"}}, nil},
	} {
		data, err := query(tc.widget, tc.config)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if tc.want != nil && !reflect.DeepEqual(data, tc.want) {
			t.Errorf("%s = %#v, want %#v", name, data, tc.want)
		}
		if rows, isList := data.([]map[string]any); tc.want == nil && (!isList || len(rows) != 3) {
			t.Errorf("%s = %#v, want the three products", name, data)
		}
		if strings.Contains(fmt.Sprint(data), "7331") {
			t.Errorf("%s returned the hidden cost: %v", name, data)
		}
	}

	widgets := []string{"pivot-chart", "kpi-grid", "chart-timeseries", "entity-list", "alert-list", "kpi-metric"}
	for name, tc := range map[string]struct {
		config    map[string]any
		forbidden bool
	}{
		"filter on the payload":      {map[string]any{"filters": map[string]any{"raw_payload": map[string]any{"$ne": ""}}}, false},
		"filter on metadata":         {map[string]any{"filters": map[string]any{"metadata": "x"}}, false},
		"filter on an array":         {map[string]any{"filters": map[string]any{"tags": "x"}}, false},
		"filter on the hidden field": {map[string]any{"filters": map[string]any{"cost_price": map[string]any{"$gt": 50}}}, true},
		"period on the payload":      {map[string]any{"period": "30d", "dateField": "raw_payload"}, false},
		"days of the payload":        {map[string]any{"date_field": "metadata"}, false},
		"days of the hidden field":   {map[string]any{"date_field": "cost_price"}, true},
		"alerts on the payload":      {map[string]any{"status_field": "raw_payload", "alert_values": []any{"x"}}, false},
		"alerts on the hidden field": {map[string]any{"statusField": "cost_price", "alert_values": []any{"7331.5"}}, true},
	} {
		for _, widget := range widgets {
			if strings.HasPrefix(name, "alerts") && widget != "alert-list" {
				continue
			}
			data, err := query(widget, tc.config)
			if err == nil || apperr.IsForbidden(err) != tc.forbidden || (!tc.forbidden && !apperr.IsBadRequest(err)) {
				t.Errorf("%s, %s: %v (data %v), want it refused (forbidden: %v)", widget, name, err, data, tc.forbidden)
			}
		}
	}
}

// A period is applied to a date column the entity has: the builder's
// sale_date on an invoice falls back to created_at instead of being dropped
// with the filter. The series is cut into the company's calendar days on
// that same column.
func TestQueryWidgetData_PeriodAndDaysUseTheEntitysDateColumn(t *testing.T) {
	repo := sixtyInvoices()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Asia/Riyadh"})
	svc := totalsService(t, repo)
	var seen []plugincaps.ReportQuery
	svc.crudPort = groupingPort{CRUDPort: svc.crudPort, seen: &seen}

	queryWidget(t, svc, "chart-timeseries", map[string]any{"entity": "Invoice", "dateField": "sale_date", "period": "30d"})
	if len(seen) != 1 {
		t.Fatalf("%d totals queries, want 1", len(seen))
	}
	got := seen[0]
	if want := []plugincaps.ReportColumn{{Field: "created_at", DateBucket: "day"}}; !reflect.DeepEqual(got.Columns, want) || got.TimeZone != "Asia/Riyadh" {
		t.Fatalf("series columns = %+v in %q, want %+v in Asia/Riyadh", got.Columns, got.TimeZone, want)
	}
	window, _ := got.Filters["created_at"].(map[string]any)
	start, _ := window["$gte"].(time.Time)
	if _, lost := got.Filters["sale_date"]; lost || start.IsZero() || start.UTC().Hour() != 21 {
		t.Fatalf("filters = %v, want the 30 days from midnight in Riyadh (21:00 UTC) on created_at", got.Filters)
	}

	// The same column on the widgets that read rows or one figure.
	ctx := adminCtx(t)
	filters, err := svc.widgetFilters(ctx, "company-test", "Invoice", map[string]any{"dateField": "sale_date", "period": "7d"}, svc.widgetColumns(ctx, "Invoice"), false)
	if _, lost := filters["sale_date"]; err != nil || lost || filters["created_at"] == nil {
		t.Fatalf("filters = %v (%v), want the period on created_at", filters, err)
	}
	// A configured date column the entity has is the one used.
	seen = nil
	queryWidget(t, svc, "chart-timeseries", map[string]any{"entity": "Invoice", "date_field": "invoice_date", "period": "7d"})
	if len(seen) != 1 || seen[0].Columns[0].Field != "invoice_date" || seen[0].Filters["invoice_date"] == nil || seen[0].Filters["created_at"] != nil {
		t.Fatalf("totals queries = %+v, want the period and the days on invoice_date", seen)
	}
}

// The period never replaces a filter: a date field that is the caller's row
// scope (or any field already filtered) is refused, and so is a field that
// is not a date.
func TestQueryWidgetData_PeriodNeverReplacesAFilter(t *testing.T) {
	typed := totalsService(t, sixtyInvoices())
	typed.auth = ownScopeAuth{}
	untyped := totalsService(t, sixtyInvoices())
	untyped.auth = ownScopeAuth{}
	untyped.columnTypes = nil
	ctx := adminCtx(t)
	for name, config := range map[string]map[string]any{
		"the row scope field":        {"period": "30d", "dateField": "created_by"},
		"the company field":          {"period": "30d", "dateField": "company_id"},
		"a field the widget filters": {"period": "30d", "dateField": "invoice_date", "filters": map[string]any{"invoice_date": "2026-03-01"}},
	} {
		config["entity"] = "Invoice"
		for label, svc := range map[string]*DefaultConfigService{"typed": typed, "untyped": untyped} {
			for _, widget := range []string{"entity-list", "alert-list", "kpi-metric", "pivot-chart", "kpi-grid", "chart-timeseries"} {
				_, err := svc.QueryWidgetData(ctx, types.QueryWidgetDataRequest{
					TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: widget, Config: config,
				})
				if !apperr.IsBadRequest(err) {
					t.Errorf("%s columns, %s with a period on %s: %v, want a validation error", label, widget, name, err)
				}
			}
		}
	}
	if _, err := typed.widgetColumns(ctx, "Invoice").dateField(map[string]any{"dateField": "total"}); !apperr.IsBadRequest(err) {
		t.Errorf("a number as date field: %v, want a validation error", err)
	}

	scoped := map[string]any{"created_by": "u-own"}
	err := untyped.applyWidgetPeriodFilter(ctx, "company-test", scoped, map[string]any{"period": "30d", "dateField": "created_by"}, untyped.widgetColumns(ctx, "Invoice"))
	if !apperr.IsBadRequest(err) || !reflect.DeepEqual(scoped, map[string]any{"created_by": "u-own"}) {
		t.Fatalf("filters = %v (%v), want the row scope kept and the period refused", scoped, err)
	}
}
