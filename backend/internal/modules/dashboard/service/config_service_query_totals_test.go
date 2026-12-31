package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// groupingPort answers QueryReport the way Postgres does, which the mock
// repository does not: it groups the matching rows and adds them up, and a
// group key comes back as the column holds it. seen records every query.
type groupingPort struct {
	plugincaps.CRUDPort
	err  error
	seen *[]plugincaps.ReportQuery
}

func (p groupingPort) QueryReport(ctx context.Context, entity string, query plugincaps.ReportQuery) ([]map[string]any, error) {
	if p.seen != nil {
		*p.seen = append(*p.seen, query)
	}
	if p.err != nil {
		return nil, p.err
	}
	rows, _, err := p.List(ctx, entity, query.Filters, 0, 0)
	if err != nil {
		return nil, err
	}
	groups := map[string]map[string]any{}
	var order []string
	group := func(key any) map[string]any {
		id := fmt.Sprint(key)
		if _, seen := groups[id]; !seen {
			groups[id] = map[string]any{}
			if len(query.Columns) > 0 {
				groups[id][query.Columns[0].Field] = key
			}
			for _, agg := range query.Aggregations {
				groups[id][agg.Alias] = 0.0
			}
			order = append(order, id)
		}
		return groups[id]
	}
	if len(query.Columns) == 0 {
		group(nil)
	}
	for _, row := range rows {
		var key any
		if len(query.Columns) > 0 {
			key = row[query.Columns[0].Field]
			if day, ok := key.(string); ok && query.Columns[0].DateBucket == "day" {
				key = day[:10]
			}
		}
		totals := group(key)
		for _, agg := range query.Aggregations {
			switch agg.Type {
			case "COUNT":
				totals[agg.Alias] = floatOf(totals[agg.Alias]) + 1.0
			case "SUM":
				if row[agg.Field] != nil {
					totals[agg.Alias] = floatOf(totals[agg.Alias]) + floatOf(row[agg.Field])
				}
			case "AVG":
				if row[agg.Field] != nil {
					ck := "__avg_cnt_" + agg.Alias
					sk := "__avg_sum_" + agg.Alias
					n := floatOf(totals[ck]) + 1
					sum := floatOf(totals[sk]) + floatOf(row[agg.Field])
					totals[ck], totals[sk], totals[agg.Alias] = n, sum, sum/n
				}
			case "MIN":
				if row[agg.Field] != nil {
					val := floatOf(row[agg.Field])
					sk := "__min_set_" + agg.Alias
					if totals[sk] == nil || val < floatOf(totals[agg.Alias]) {
						totals[sk], totals[agg.Alias] = true, val
					}
				}
			case "MAX":
				if row[agg.Field] != nil {
					val := floatOf(row[agg.Field])
					sk := "__max_set_" + agg.Alias
					if totals[sk] == nil || val > floatOf(totals[agg.Alias]) {
						totals[sk], totals[agg.Alias] = true, val
					}
				}
			default:
				return nil, fmt.Errorf("unknown agg %s", agg.Type)
			}
		}
	}
	for _, totals := range groups {
		for k := range totals {
			if len(k) > 2 && k[:2] == "__" {
				delete(totals, k)
			}
		}
	}
	sort.Strings(order)
	out := make([]map[string]any, 0, len(order))
	for _, id := range order {
		out = append(out, groups[id])
	}
	return out, nil
}

// widgetTestColumns are the columns of the entities these tests seed, typed
// as Postgres reports them.
func widgetTestColumns(context.Context, string) (map[string]repository.EntityColumn, error) {
	text := repository.EntityColumn{Type: "text", Category: "S"}
	number := repository.EntityColumn{Type: "numeric", Category: "N"}
	moment := repository.EntityColumn{Type: "timestamp with time zone", Category: "D"}
	document := repository.EntityColumn{Type: "jsonb", Category: "U"}
	return map[string]repository.EntityColumn{
		"id": text, "tenant_id": text, "company_id": text, "created_by": text, "name": text, "status": text,
		"payment_status": text, "total": number, "tax": number, "cost_price": number,
		"invoice_date": moment, "created_at": moment,
		"raw_payload": document, "metadata": document, "tags": {Type: "text[]", Category: "A"},
	}, nil
}

// sixtyInvoices is more rows than one widget page (50) holds: 40 paid on the
// first day, 20 overdue on the second, each of 10 with 1 of tax.
func sixtyInvoices() *testutil.MockEntityRepository {
	repo := testutil.NewMockEntityRepository()
	for i := range 60 {
		status, day := "paid", "2026-03-01T09:00:00Z"
		if i >= 40 {
			status, day = "overdue", "2026-03-02T09:00:00Z"
		}
		repo.Seed("Invoice", map[string]any{
			"id": fmt.Sprintf("i%02d", i), "tenant_id": "tenant-test", "company_id": "company-test", "created_by": "u-own",
			"payment_status": status, "invoice_date": day, "total": 10.0, "tax": 1.0, "cost_price": 4.0,
		})
	}
	return repo
}

func totalsService(t *testing.T, repo *testutil.MockEntityRepository) *DefaultConfigService {
	t.Helper()
	svc := newConfigTestService(t, nil, repo, nil)
	svc.crudPort = groupingPort{CRUDPort: svc.crudPort}
	svc.columnTypes = widgetTestColumns
	return svc
}

func queryWidget(t *testing.T, svc *DefaultConfigService, widget string, config map[string]any) any {
	t.Helper()
	out, err := svc.QueryWidgetData(adminCtx(t), types.QueryWidgetDataRequest{
		TenantID: "tenant-test", CompanyID: "company-test", WidgetTypeKey: widget, Config: config,
	})
	if err != nil {
		t.Fatalf("%s: %v", widget, err)
	}
	return out.Data
}

// A KPI grid counts and adds up every matching row, not the first page.
func TestQueryWidgetData_KPIGridTotalsEveryRow(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	svc.auth = ownScopeAuth{}
	data := queryWidget(t, svc, "kpi-grid", map[string]any{
		"entity": "Invoice",
		"metrics": []any{
			map[string]any{"label": "Tax", "field": "tax", "agg": "sum"},
			map[string]any{"label": "Average", "field": "total", "agg": "avg"},
			map[string]any{"label": "Cost", "field": "cost_price", "agg": "sum"},
			map[string]any{"label": "Missing", "field": "no_such_field", "agg": "sum"},
			map[string]any{"label": "Records", "field": "__count__", "agg": "count"},
		},
	})
	want := map[string]any{"count": int64(60), "sums": map[string]any{"tax": 60.0, "total": 600.0}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("kpi grid = %#v, want %#v (no sum of the hidden cost_price or of a missing field)", data, want)
	}
}

// A pivot groups and adds up every matching row.
func TestQueryWidgetData_PivotTotalsEveryRow(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	data := queryWidget(t, svc, "pivot-chart", map[string]any{
		"entity": "Invoice", "rows": []any{"payment_status"}, "valueField": "tax", "agg": "sum",
	})
	want := map[string]any{"groups": []map[string]any{
		{"key": "overdue", "count": 20.0, "sum": 20.0},
		{"key": "paid", "count": 40.0, "sum": 40.0},
	}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("pivot = %#v, want %#v", data, want)
	}

	// With no usable group field the rows are one group.
	data = queryWidget(t, svc, "pivot-chart", map[string]any{"entity": "Invoice", "field": "__count__", "agg": "count"})
	want = map[string]any{"groups": []map[string]any{{"key": nil, "count": 60.0, "sum": 0.0}}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("ungrouped pivot = %#v, want %#v", data, want)
	}
	data = queryWidget(t, totalsService(t, nil), "pivot-chart", map[string]any{"entity": "Invoice"})
	if want := map[string]any{"groups": []map[string]any{}}; !reflect.DeepEqual(data, want) {
		t.Fatalf("pivot over no rows = %#v, want %#v", data, want)
	}
}

// A time series of anything but plain sale revenue is a point per day over
// every matching row.
func TestQueryWidgetData_TimeSeriesTotalsEveryRow(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	series := func(agg string) any {
		return queryWidget(t, svc, "chart-timeseries", map[string]any{
			"entity": "Invoice", "dateField": "invoice_date", "valueField": "total", "agg": agg,
		})
	}
	want := []map[string]any{
		{"date": "2026-03-01", "value": 400.0, "count": 40.0},
		{"date": "2026-03-02", "value": 200.0, "count": 20.0},
	}
	if got := series("sum"); !reflect.DeepEqual(got, want) {
		t.Fatalf("sum series = %#v, want %#v", got, want)
	}
	want[0]["value"], want[1]["value"] = 10.0, 10.0
	if got := series("avg"); !reflect.DeepEqual(got, want) {
		t.Fatalf("average series = %#v, want %#v", got, want)
	}
	want[0]["value"], want[1]["value"] = 40.0, 20.0
	if got := series("count"); !reflect.DeepEqual(got, want) {
		t.Fatalf("count series = %#v, want %#v", got, want)
	}
}

// When the totals cannot be read (the query fails, or the entity's columns
// are not known), the widget still gets its rows.
func TestQueryWidgetData_TotalsFallBackToRows(t *testing.T) {
	failing := totalsService(t, sixtyInvoices())
	failing.crudPort = groupingPort{CRUDPort: failing.crudPort, err: errors.New("no such column")}
	untyped := totalsService(t, sixtyInvoices())
	untyped.columnTypes = nil
	for name, svc := range map[string]*DefaultConfigService{"failing query": failing, "unknown columns": untyped} {
		data := queryWidget(t, svc, "pivot-chart", map[string]any{"entity": "Invoice", "rows": []any{"payment_status"}})
		if rows, ok := data.([]map[string]any); !ok || len(rows) != 50 {
			t.Fatalf("%s: fallback = %T (%d rows), want the first page of 50 rows", name, data, len(rows))
		}
	}
}

// An alert list reads the rows in an alert status, wherever they sit in the
// entity, with the status field among their columns.
func TestQueryWidgetData_AlertListFiltersOnItsStatusField(t *testing.T) {
	svc := totalsService(t, sixtyInvoices())
	data := queryWidget(t, svc, "alert-list", map[string]any{
		"entity": "Invoice", "status_field": "payment_status", "alert_values": []any{" Overdue "}, "limit": 10.0,
	})
	rows, _ := data.([]map[string]any)
	if len(rows) != 10 {
		t.Fatalf("alert rows = %d, want 10 of the 20 overdue invoices", len(rows))
	}
	for _, row := range rows {
		if row["payment_status"] != "overdue" {
			t.Fatalf("row %v is not an alert", row)
		}
	}
}

// An alert value matches the stored status whatever the letter case of
// either, as the list did when it filtered its rows in the browser.
func TestQueryWidgetData_AlertListIgnoresLetterCase(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for i, status := range []string{"OVERDUE", "Overdue", "overdue", "FAILED", "In Review", "paid"} {
		repo.Seed("Invoice", map[string]any{
			"id": fmt.Sprintf("i%d", i), "tenant_id": "tenant-test", "company_id": "company-test", "payment_status": status,
		})
	}
	svc := totalsService(t, repo)
	for name, tc := range map[string]struct {
		values []any
		want   int
	}{
		"one value":      {[]any{"overdue"}, 3},
		"several values": {[]any{"overdue", "Failed", "in review"}, 5},
	} {
		data := queryWidget(t, svc, "alert-list", map[string]any{
			"entity": "Invoice", "status_field": "payment_status", "alert_values": tc.values,
		})
		if rows, _ := data.([]map[string]any); len(rows) != tc.want {
			t.Errorf("%s: %d alert rows, want %d (%v)", name, len(rows), tc.want, rows)
		}
	}
}

func TestAlertListConfig(t *testing.T) {
	got := alertListConfig(map[string]any{
		"entity": "Invoice", "status_field": "payment_status", "alert_values": []any{"Overdue", "failed", "", "OVERDUE"},
		"filters": map[string]any{"invoice_type": "sales"},
	})
	wantFilters := map[string]any{
		"invoice_type":   "sales",
		"payment_status": map[string]any{"$in": []any{"Overdue", "overdue", "OVERDUE", "failed", "FAILED", "Failed"}},
	}
	if got["statusField"] != "payment_status" || !reflect.DeepEqual(got["filters"], wantFilters) {
		t.Fatalf("config = %#v, want statusField payment_status and filters %#v", got, wantFilters)
	}
	if fields := widgetRowFields(got); len(fields) == 0 || fields[0] != "payment_status" {
		t.Fatalf("row fields = %v, want the status field read", fields)
	}
	one := alertListConfig(map[string]any{"alert_values": []any{" Late "}})
	if want := map[string]any{"status": map[string]any{"$ieq": "Late"}}; !reflect.DeepEqual(one["filters"], want) {
		t.Fatalf("filters = %#v, want %#v", one["filters"], want)
	}

	// A filter the widget already names on the field is kept; no values, no filter.
	own := alertListConfig(map[string]any{"alert_values": []any{"late"}, "filters": map[string]any{"status": "late"}})
	if !reflect.DeepEqual(own["filters"], map[string]any{"status": "late"}) {
		t.Fatalf("filters = %#v, want the widget's own status filter", own["filters"])
	}
	if none := alertListConfig(map[string]any{"entity": "Invoice"}); len(none["filters"].(map[string]any)) != 0 {
		t.Fatalf("filters = %#v, want none", none["filters"])
	}
}

func TestQueryEntityAggregate_SupportsAvgMinMaxAndRejectsUnknown(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Invoice",
		map[string]any{"id": "i1", "tenant_id": "tenant-test", "company_id": "company-test", "total": 10.0, "payment_status": "paid"},
		map[string]any{"id": "i2", "tenant_id": "tenant-test", "company_id": "company-test", "total": 30.0, "payment_status": "paid"},
		map[string]any{"id": "i3", "tenant_id": "tenant-test", "company_id": "company-test", "total": nil, "payment_status": "paid"},
	)
	svc := totalsService(t, repo)
	ctx := adminCtx(t)

	for agg, want := range map[string]float64{"avg": 20.0, "min": 10.0, "max": 30.0, "sum": 40.0, "count": 3.0} {
		res, err := svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
			"field": "total", "agg": agg,
		})
		if err != nil {
			t.Fatalf("%s: %v", agg, err)
		}
		got := res.Data.(map[string]any)["value"].(float64)
		if got != want {
			t.Fatalf("%s: got %v, want %v", agg, got, want)
		}
	}
	if _, err := svc.queryEntityAggregate(ctx, "tenant-test", "company-test", "Invoice", map[string]any{
		"field": "total", "agg": "median",
	}); err == nil {
		t.Fatal("expected error for unknown agg 'median'")
	}
}
