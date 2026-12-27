package service

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type reportCall struct {
	entity string
	query  plugincaps.ReportQuery
}

// reportPort is a CRUD port that records the reports asked of it and answers
// them from a script.
type reportPort struct {
	plugincaps.CRUDPort
	calls  []reportCall
	answer func(call reportCall) []map[string]any
	// records answers the lookups of the records ids point to, by entity.
	records map[string][]map[string]any
	lookups []string
	// stuck makes every report run until its caller gives up.
	stuck bool
}

func (p *reportPort) QueryReport(ctx context.Context, entity string, query plugincaps.ReportQuery) ([]map[string]any, error) {
	call := reportCall{entity: entity, query: query}
	p.calls = append(p.calls, call)
	if p.stuck {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if p.answer == nil {
		return nil, nil
	}
	return p.answer(call), nil
}

func (p *reportPort) QueryEntityData(_ context.Context, entity string, _ plugincaps.QueryPageParams) ([]map[string]any, error) {
	p.lookups = append(p.lookups, entity)
	return p.records[entity], nil
}

func reportService(t *testing.T, auth plugincaps.AuthorizationPort) (*ReportService, *reportPort) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "timezone": "Africa/Cairo"})
	port := &reportPort{CRUDPort: crud.NewCRUDPort(repo)}
	if auth == nil {
		auth = permissiveDashAuth{}
	}
	return &ReportService{crud: port, auth: auth}, port
}

func isGrouped(call reportCall) bool { return len(call.query.Columns) > 0 }

// noViewOn refuses view on an entity: on its own resource and on every
// resource whose grant would open it.
type noViewOn struct {
	permissiveDashAuth
	resources []string
}

func withoutViewOn(entity string) noViewOn {
	return noViewOn{resources: append([]string{entity}, entitypolicy.ParentPermissionResources(entity)...)}
}

func (a noViewOn) CheckPermission(_ context.Context, resource, _ string) error {
	if slices.ContainsFunc(a.resources, func(r string) bool { return strings.EqualFold(r, resource) }) {
		return apperr.Forbidden("no access to " + resource)
	}
	return nil
}

func TestRunReport_SummaryByMonthInTheCompanyCalendar(t *testing.T) {
	svc, port := reportService(t, nil)
	port.answer = func(call reportCall) []map[string]any {
		switch {
		case len(call.query.Columns) == 1 && call.query.Columns[0].Field == "currency":
			return []map[string]any{{"currency": "EGP", "count": 3.0}}
		case isGrouped(call):
			return []map[string]any{
				{"sale_date": "2026-10-01", "sum_total": 120.5, "count": 2.0},
				{"sale_date": "2026-11-01", "sum_total": 80.0, "count": 1.0},
				{"sale_date": "2026-12-01", "sum_total": 5.0, "count": 1.0},
			}
		default:
			return []map[string]any{{"sum_total": 205.5, "count": 4.0}}
		}
	}

	got, err := svc.RunReport(adminCtx(t), types.ReportSpec{
		Dataset:  " sales ",
		Columns:  []types.ReportSpecColumn{{Field: "sale_date", Bucket: "Month"}},
		Measures: []types.ReportSpecMeasure{{Agg: "SUM", Field: "total"}, {Agg: "count", Field: "total"}},
		DateFrom: "2026-10-01", DateTo: "2026-12-31",
		Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}

	main := port.calls[0]
	if main.entity != "Sale" {
		t.Fatalf("read %q, want Sale", main.entity)
	}
	if want := []plugincaps.ReportColumn{{Field: "sale_date", DateBucket: "month"}}; !reflect.DeepEqual(main.query.Columns, want) {
		t.Errorf("columns = %+v", main.query.Columns)
	}
	wantAggs := []plugincaps.AggregationOption{{Field: "total", Type: "sum", Alias: "sum_total"}, {Type: "count", Alias: "count"}}
	if !reflect.DeepEqual(main.query.Aggregations, wantAggs) {
		t.Errorf("aggregations = %+v", main.query.Aggregations)
	}
	// A trend reads in the order of time unless the report says otherwise.
	if want := []plugincaps.ReportSort{{Key: "sale_date"}}; !reflect.DeepEqual(main.query.Sort, want) {
		t.Errorf("sort = %+v", main.query.Sort)
	}
	if main.query.Limit != 3 || main.query.TimeZone != "Africa/Cairo" {
		t.Errorf("limit %d, zone %q; want one row more than asked and the company's zone", main.query.Limit, main.query.TimeZone)
	}
	// The period is whole calendar days, the last included; the repository
	// decides which day each record falls on.
	if want := []plugincaps.ReportDays{{Field: "sale_date", From: "2026-10-01", To: "2026-12-31"}}; !reflect.DeepEqual(main.query.Days, want) {
		t.Errorf("days = %+v", main.query.Days)
	}
	if main.query.Filters["sale_date"] != nil {
		t.Errorf("the period was also sent as a filter: %+v", main.query.Filters["sale_date"])
	}
	if main.query.Filters["tenant_id"] != "tenant-test" || main.query.Filters["company_id"] != "company-test" {
		t.Errorf("filters are not scoped to the caller: %+v", main.query.Filters)
	}
	status, _ := main.query.Filters["status"].(map[string]any)
	if !reflect.DeepEqual(status["$in"], []any{"completed", "partially_refunded"}) {
		t.Errorf("status filter = %+v, want completed sales only", main.query.Filters["status"])
	}

	if len(got.Rows) != 2 || !got.Truncated {
		t.Errorf("rows %d, truncated %v; want the 2 asked for and a cut", len(got.Rows), got.Truncated)
	}
	if got.Totals["sum_total"] != 205.5 {
		t.Errorf("totals = %+v, want the figure over every record", got.Totals)
	}
	totals := port.calls[1]
	if isGrouped(totals) || !reflect.DeepEqual(totals.query.Filters, main.query.Filters) ||
		!reflect.DeepEqual(totals.query.Days, main.query.Days) || totals.query.TimeZone != main.query.TimeZone {
		t.Errorf("totals query = %+v, want the same records ungrouped", totals.query)
	}
	wantColumns := []types.ReportColumn{
		{Key: "sale_date", Title: "Sale date", Kind: "date", Role: "column", Bucket: "month"},
		{Key: "sum_total", Title: "Total", Kind: "money", Role: "measure"},
		{Key: "count", Title: "Records", Kind: "number", Role: "measure"},
	}
	if !reflect.DeepEqual(got.Columns, wantColumns) {
		t.Errorf("columns = %+v", got.Columns)
	}
	if len(got.Notes) != 1 || !strings.HasPrefix(got.Notes[0], "Completed sales only") {
		t.Errorf("notes = %q", got.Notes)
	}
	// Every sale in it is in one currency: the amounts are in that one.
	if got.Currency != "EGP" || got.MixedCurrencies {
		t.Errorf("currency %q, mixed %v", got.Currency, got.MixedCurrencies)
	}
	wantSpec := types.ReportSpec{
		Dataset:  "sales",
		Columns:  []types.ReportSpecColumn{{Field: "sale_date", Bucket: "month"}},
		Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}, {Agg: "count"}},
		DateFrom: "2026-10-01", DateTo: "2026-12-31", DateField: "sale_date",
		Sort:  []types.ReportSpecSort{{By: "sale_date"}},
		Limit: 2,
	}
	if !reflect.DeepEqual(got.Spec, wantSpec) {
		t.Errorf("spec as run = %+v\nwant %+v", got.Spec, wantSpec)
	}
}

func TestRunReport_ItsOwnStatusFilterReplacesTheDefault(t *testing.T) {
	for name, spec := range map[string]types.ReportSpec{
		"grouped by status": {
			Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "status"}},
			Measures: []types.ReportSpecMeasure{{Agg: "count"}},
		},
		"filtered on status": {
			Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "count"}},
			Filters: []types.ReportSpecFilter{{Field: "status", Op: "eq", Value: "Voided"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, port := reportService(t, nil)
			got, err := svc.RunReport(adminCtx(t), spec)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Notes) != 0 {
				t.Errorf("notes = %q, want none", got.Notes)
			}
			status := port.calls[0].query.Filters["status"]
			if name == "grouped by status" && status != nil {
				t.Errorf("status filter = %+v, want none", status)
			}
			// Text is matched as typed, whatever its case.
			if name == "filtered on status" && !reflect.DeepEqual(status, map[string]any{"$ieq": "Voided"}) {
				t.Errorf("status filter = %+v", status)
			}
		})
	}
}

func TestRunReport_ListSortsAsAskedAndFiltersByKind(t *testing.T) {
	svc, port := reportService(t, nil)
	_, err := svc.RunReport(adminCtx(t), types.ReportSpec{
		Dataset: "invoices",
		Columns: []types.ReportSpecColumn{{Field: "invoice_number"}, {Field: "customer_name"}, {Field: "balance_due"}, {Field: "due_at"}},
		Filters: []types.ReportSpecFilter{
			{Field: "balance_due", Op: "gt", Value: "0"},
			{Field: "balance_due", Op: "lte", Value: "5000"},
			{Field: "invoice_type", Op: "in", Values: []string{"sales", ""}},
			{Field: "due_at", Op: "lt", Value: "2026-12-01"},
		},
		Sort: []types.ReportSpecSort{{By: "balance_due", Desc: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	query := port.calls[0].query
	// The list itself is one ungrouped read; a second asks which currencies
	// the amounts it shows are in.
	if len(query.Aggregations) != 0 || len(port.calls) != 2 || port.calls[1].query.Columns[0].Field != "currency" {
		t.Fatalf("got %d reads, aggregations %+v", len(port.calls), query.Aggregations)
	}
	// A date in a list is read as its day on the company's calendar.
	if due := query.Columns[3]; due != (plugincaps.ReportColumn{Field: "due_at", DateBucket: "day"}) {
		t.Errorf("due column = %+v", due)
	}
	if want := []plugincaps.ReportSort{{Key: "balance_due", Desc: true}}; !reflect.DeepEqual(query.Sort, want) {
		t.Errorf("sort = %+v", query.Sort)
	}
	if query.Limit != reportDefaultLimit+1 {
		t.Errorf("limit = %d", query.Limit)
	}
	if want := map[string]any{"$gt": 0.0, "$lte": 5000.0}; !reflect.DeepEqual(query.Filters["balance_due"], want) {
		t.Errorf("balance filter = %+v", query.Filters["balance_due"])
	}
	if want := map[string]any{"$in": []any{"sales", ""}}; !reflect.DeepEqual(query.Filters["invoice_type"], want) {
		t.Errorf("type filter = %+v", query.Filters["invoice_type"])
	}
	// Before 1 December is up to and including 30 November.
	if want := []plugincaps.ReportDays{{Field: "due_at", To: "2026-11-30"}}; !reflect.DeepEqual(query.Days, want) {
		t.Errorf("days = %+v", query.Days)
	}
}

func TestRunReport_RefusesWhatItCannotRunAsAsked(t *testing.T) {
	count := []types.ReportSpecMeasure{{Agg: "count"}}
	cases := map[string]types.ReportSpec{
		"unknown dataset":           {Dataset: "payroll", Measures: count},
		"nothing to show":           {Dataset: "sales"},
		"unknown column":            {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "customer_email"}}},
		"a figure nobody keeps":     {Dataset: "customers", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total_purchases"}}},
		"column twice":              {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "status"}, {Field: "status"}}},
		"period of a text field":    {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "status", Bucket: "month"}}, Measures: count},
		"unknown period":            {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "sale_date", Bucket: "decade"}}, Measures: count},
		"period in a list":          {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "sale_date", Bucket: "month"}}},
		"too many groups":           {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "status"}, {Field: "currency"}, {Field: "cashier_name"}, {Field: "payment_method"}}, Measures: count},
		"sum of a text field":       {Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "status"}}},
		"sum of nothing":            {Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum"}}},
		"unknown measure":           {Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "median", Field: "total"}}},
		"measure twice":             {Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}, {Agg: "sum", Field: "total"}}},
		"filter on unknown field":   {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "margin", Op: "gt", Value: "1"}}},
		"text compared by size":     {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "status", Op: "gt", Value: "a"}}},
		"number that is not one":    {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "total", Op: "gt", Value: "lots"}}},
		"in without values":         {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "status", Op: "in"}}},
		"date that is not one":      {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "sale_date", Op: "gte", Value: "last week"}}},
		"date not equal":            {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "sale_date", Op: "ne", Value: "2026-01-01"}}},
		"same filter twice":         {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "total", Op: "gt", Value: "1"}, {Field: "total", Op: "gt", Value: "2"}}},
		"period and a date filter":  {Dataset: "sales", Measures: count, DateFrom: "2026-01-01", Filters: []types.ReportSpecFilter{{Field: "sale_date", Op: "lt", Value: "2026-02-01"}}},
		"period by a text field":    {Dataset: "sales", Measures: count, DateFrom: "2026-01-01", DateField: "status"},
		"period without a date":     {Dataset: "stock_levels", Measures: count, DateFrom: "2026-01-01"},
		"period ending before":      {Dataset: "sales", Measures: count, DateFrom: "2026-02-01", DateTo: "2026-01-01"},
		"period not a day":          {Dataset: "sales", Measures: count, DateTo: "December"},
		"sort by something else":    {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "status"}}, Measures: count, Sort: []types.ReportSpecSort{{By: "total"}}},
		"sort by an unshown column": {Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "sale_number"}}, Sort: []types.ReportSpecSort{{By: "sale_date"}}},
		"a record by exclusion":     {Dataset: "products", Measures: count, Filters: []types.ReportSpecFilter{{Field: "category_id", Op: "ne", Value: "c-1"}}},
		"a value far too long":      {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "status", Op: "eq", Value: strings.Repeat("x", reportMaxValueRunes+1)}}},
		"too many values":           {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "status", Op: "in", Values: make([]string, reportMaxInValues+1)}}},
		"a date bounded twice":      {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "sale_date", Op: "gte", Value: "2026-01-01"}, {Field: "sale_date", Op: "gt", Value: "2026-01-05"}}},
		"days that leave nothing":   {Dataset: "sales", Measures: count, Filters: []types.ReportSpecFilter{{Field: "sale_date", Op: "gte", Value: "2026-02-01"}, {Field: "sale_date", Op: "lt", Value: "2026-01-05"}}},
	}
	for name, spec := range cases {
		t.Run(name, func(t *testing.T) {
			svc, port := reportService(t, nil)
			_, err := svc.RunReport(adminCtx(t), spec)
			if err == nil {
				t.Fatal("ran")
			}
			if status := apperr.HTTPStatus(err); status != 422 {
				t.Errorf("status = %d (%v), want 422", status, err)
			}
			if len(port.calls) != 0 {
				t.Errorf("read the data %d times before refusing", len(port.calls))
			}
		})
	}
}

func TestRunReport_ReadsAsTheCaller(t *testing.T) {
	t.Run("needs view on the records", func(t *testing.T) {
		svc, port := reportService(t, withoutViewOn("Sale"))
		_, err := svc.RunReport(adminCtx(t), types.ReportSpec{Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "count"}}})
		if apperr.HTTPStatus(err) != 403 || len(port.calls) != 0 {
			t.Fatalf("err = %v after %d reads, want a refusal before any read", err, len(port.calls))
		}
	})
	t.Run("uses only fields the role may read", func(t *testing.T) {
		for name, spec := range map[string]types.ReportSpec{
			"as a column":  {Dataset: "products", Columns: []types.ReportSpecColumn{{Field: "name"}, {Field: "cost_price"}}},
			"as a measure": {Dataset: "products", Measures: []types.ReportSpecMeasure{{Agg: "avg", Field: "cost_price"}}},
			"as a filter": {
				Dataset: "products", Measures: []types.ReportSpecMeasure{{Agg: "count"}},
				Filters: []types.ReportSpecFilter{{Field: "cost_price", Op: "gt", Value: "50"}},
			},
		} {
			svc, port := reportService(t, ownScopeAuth{})
			_, err := svc.RunReport(adminCtx(t), spec)
			if apperr.HTTPStatus(err) != 403 || len(port.calls) != 0 {
				t.Errorf("%s: err = %v after %d reads, want 403 before any read", name, err, len(port.calls))
			}
		}
	})
	t.Run("is narrowed to the caller's own records", func(t *testing.T) {
		svc, port := reportService(t, ownScopeAuth{})
		_, err := svc.RunReport(adminCtx(t), types.ReportSpec{
			Dataset: "products", Columns: []types.ReportSpecColumn{{Field: "product_type"}},
			Measures: []types.ReportSpecMeasure{{Agg: "count"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for i, call := range port.calls {
			if call.query.Filters["created_by"] != "u-own" {
				t.Errorf("read %d is not narrowed to the caller: %+v", i, call.query.Filters)
			}
		}
	})
}

func TestRunReport_WarnsWhenAmountsAreInSeveralCurrencies(t *testing.T) {
	answer := func(call reportCall) []map[string]any {
		if len(call.query.Columns) == 1 && call.query.Columns[0].Field == "currency" && call.query.Aggregations[0].Alias == "count" && len(call.query.Aggregations) == 1 {
			return []map[string]any{{"currency": "USD", "count": 1.0}, {"currency": "EGP", "count": 9.0}, {"currency": nil, "count": 1.0}}
		}
		return nil
	}
	svc, port := reportService(t, nil)
	port.answer = answer
	got, err := svc.RunReport(adminCtx(t), types.ReportSpec{
		Dataset: "payments", Columns: []types.ReportSpecColumn{{Field: "payment_method"}},
		Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "amount"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Notes, func(note string) bool { return strings.Contains(note, "more than one currency (EGP, USD)") }) ||
		!got.MixedCurrencies || got.Currency != "" {
		t.Errorf("notes = %q, mixed %v, currency %q", got.Notes, got.MixedCurrencies, got.Currency)
	}

	// Kept apart by currency, or only counted, there is nothing to warn of.
	for name, spec := range map[string]types.ReportSpec{
		"apart": {
			Dataset: "payments", Columns: []types.ReportSpecColumn{{Field: "currency"}},
			Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "amount"}},
		},
		"counted": {Dataset: "payments", Columns: []types.ReportSpecColumn{{Field: "payment_method"}}, Measures: []types.ReportSpecMeasure{{Agg: "count"}}},
	} {
		svc, port := reportService(t, nil)
		port.answer = answer
		got, err := svc.RunReport(adminCtx(t), spec)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(got.Notes, func(note string) bool { return strings.Contains(note, "currency") }) {
			t.Errorf("%s: notes = %q", name, got.Notes)
		}
	}
}

func TestRunReport_NamesTheRecordsIdsPointTo(t *testing.T) {
	answer := func(call reportCall) []map[string]any {
		if !isGrouped(call) || call.query.Columns[0].Field != "supplier_id" {
			return nil
		}
		return []map[string]any{
			{"supplier_id": "v-1", "sum_total": 900.0},
			{"supplier_id": "v-gone", "sum_total": 40.0},
			{"supplier_id": nil, "sum_total": 5.0},
		}
	}
	spec := types.ReportSpec{
		Dataset: "purchase_orders", Columns: []types.ReportSpecColumn{{Field: "supplier_id"}},
		Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}},
	}

	svc, port := reportService(t, nil)
	port.answer = answer
	port.records = map[string][]map[string]any{"Vendor": {{"id": "v-1", "name": "Nile Paper"}}}
	got, err := svc.RunReport(adminCtx(t), spec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0]["supplier_id"] != "Nile Paper" || got.Rows[0]["supplier_id__id"] != "v-1" {
		t.Errorf("row = %+v, want the supplier's name with its id beside it", got.Rows[0])
	}
	if got.Rows[1]["supplier_id"] != "v-gone" || got.Rows[2]["supplier_id"] != nil {
		t.Errorf("rows without a name changed: %+v, %+v", got.Rows[1], got.Rows[2])
	}

	// Without view on suppliers the ids stay ids and nothing is looked up.
	svc, port = reportService(t, withoutViewOn("Vendor"))
	port.answer = answer
	port.records = map[string][]map[string]any{"Vendor": {{"id": "v-1", "name": "Nile Paper"}}}
	got, err = svc.RunReport(adminCtx(t), spec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0]["supplier_id"] != "v-1" || len(port.lookups) != 0 {
		t.Errorf("row = %+v after %d lookups, want the bare id and no lookup", got.Rows[0], len(port.lookups))
	}
}

func TestListReportDatasets_OffersWhatTheCallerMayRead(t *testing.T) {
	svc, _ := reportService(t, nil)
	all, err := svc.ListReportDatasets(adminCtx(t), types.ListReportDatasetsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Datasets) != len(reportDatasets) {
		t.Fatalf("offered %d datasets of %d", len(all.Datasets), len(reportDatasets))
	}

	svc, _ = reportService(t, withoutViewOn("Sale"))
	some, _ := svc.ListReportDatasets(adminCtx(t), types.ListReportDatasetsRequest{})
	if slices.ContainsFunc(some.Datasets, func(d types.ReportDataset) bool { return d.Key == "sales" }) {
		t.Error("offered sales to a caller who may not view them")
	}

	svc, _ = reportService(t, ownScopeAuth{})
	hidden, _ := svc.ListReportDatasets(adminCtx(t), types.ListReportDatasetsRequest{})
	for _, d := range hidden.Datasets {
		if d.Key != "products" {
			continue
		}
		if slices.ContainsFunc(d.Fields, func(f types.ReportDatasetField) bool { return f.Name == "cost_price" }) {
			t.Error("offered a field the role may not read")
		}
	}
}

func TestListReportFieldValues(t *testing.T) {
	svc, port := reportService(t, nil)
	port.answer = func(reportCall) []map[string]any {
		return []map[string]any{{"status": "completed", "count": 40.0}, {"status": "voided", "count": 2.0}, {"status": nil, "count": 1.0}}
	}
	got, err := svc.ListReportFieldValues(adminCtx(t), types.ReportFieldValuesRequest{Dataset: "sales", Field: "status", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := []types.ReportFieldValue{{Value: "completed", Count: 40}, {Value: "voided", Count: 2}}
	if !reflect.DeepEqual(got.Values, want) || !got.Truncated {
		t.Errorf("values = %+v, truncated %v", got.Values, got.Truncated)
	}
	query := port.calls[0].query
	// Every value the field takes, most common first: not only those of the
	// records a report would keep by default.
	if query.Filters["status"] != nil || !reflect.DeepEqual(query.Sort, []plugincaps.ReportSort{{Key: "count", Desc: true}}) || query.Limit != 3 {
		t.Errorf("query = %+v", query)
	}

	for name, req := range map[string]types.ReportFieldValuesRequest{
		"a number":      {Dataset: "sales", Field: "total"},
		"a date":        {Dataset: "sales", Field: "sale_date"},
		"unknown field": {Dataset: "sales", Field: "margin"},
		"unknown data":  {Dataset: "payroll", Field: "status"},
	} {
		if _, err := svc.ListReportFieldValues(adminCtx(t), req); apperr.HTTPStatus(err) != 422 {
			t.Errorf("%s: err = %v, want 422", name, err)
		}
	}
}

func TestReportCatalogIsWellFormed(t *testing.T) {
	kinds := []string{reportText, reportNumber, reportMoney, reportDate, reportBoolean}
	keys := map[string]bool{}
	for _, d := range reportDatasets {
		if keys[d.key] || d.key == "" || d.title == "" || d.entity == "" || d.description == "" {
			t.Errorf("dataset %q is incomplete or listed twice", d.key)
		}
		keys[d.key] = true
		names := map[string]bool{}
		for _, f := range d.fields {
			if names[f.name] || f.title == "" || !slices.Contains(kinds, f.kind) {
				t.Errorf("%s.%s is incomplete or listed twice", d.key, f.name)
			}
			names[f.name] = true
			if f.measure != (f.kind == reportNumber || f.kind == reportMoney) {
				t.Errorf("%s.%s: a measure is a number or an amount, and every one of those is a measure", d.key, f.name)
			}
			if (f.refEntity == "") != (f.refLabel == "") {
				t.Errorf("%s.%s names a record without its label, or a label without its record", d.key, f.name)
			}
		}
		if (d.kindField == "") != (d.kindNote == "") {
			t.Errorf("%s: a kind field needs its note, and a note its field", d.key)
		}
		for what, name := range map[string]string{"date": d.dateField, "currency": d.currencyField, "kind": d.kindField} {
			if name != "" && !names[name] {
				t.Errorf("%s: its %s field %q is not one of its fields", d.key, what, name)
			}
		}
		if f, _ := d.field(d.dateField); d.dateField != "" && f.kind != reportDate {
			t.Errorf("%s: %s is not a date", d.key, d.dateField)
		}
		for _, def := range d.defaults {
			if !names[def.field] || def.note == "" {
				t.Errorf("%s: default on %q needs a listed field and a note", d.key, def.field)
			}
		}
	}
}

// ownRecords is a role limited to its own records: an entity in scoped is
// narrowed to the user's rows, any other is not narrowed at all.
type ownRecords struct {
	permissiveDashAuth
	scoped []string
}

func (ownRecords) DataScopeType(context.Context, string) string { return "own" }

func (a ownRecords) ApplyDataScopeToFilters(_ context.Context, entity string, filters map[string]any) map[string]any {
	if slices.Contains(a.scoped, entity) {
		filters["created_by"] = "u-own"
	}
	return filters
}

func TestRunReport_ARoleLimitedToItsOwnRecords(t *testing.T) {
	count := []types.ReportSpecMeasure{{Agg: "count"}}
	auth := ownRecords{scoped: []string{"Invoice", "Expense", plugincaps.SaleFigures}}

	// Nothing narrows payments to the role's own: no company-wide figures.
	svc, port := reportService(t, auth)
	_, err := svc.RunReport(adminCtx(t), types.ReportSpec{Dataset: "payments", Measures: count})
	if apperr.HTTPStatus(err) != 403 || len(port.calls) != 0 {
		t.Fatalf("payments: err = %v after %d reads, want 403 before any read", err, len(port.calls))
	}
	if _, err := svc.ListReportFieldValues(adminCtx(t), types.ReportFieldValuesRequest{Dataset: "payments", Field: "payment_method"}); apperr.HTTPStatus(err) != 403 {
		t.Errorf("payment values: err = %v, want 403", err)
	}

	// Expenses are narrowed by the role's data scope, sales to what it rang up.
	for dataset, want := range map[string]any{"expenses": "u-own", "sales": "u-own"} {
		svc, port := reportService(t, auth)
		if _, err := svc.RunReport(adminCtx(t), types.ReportSpec{Dataset: dataset, Measures: count}); err != nil {
			t.Fatalf("%s: %v", dataset, err)
		}
		if got := port.calls[0].query.Filters["created_by"]; got != want {
			t.Errorf("%s is narrowed to %v, want %v", dataset, got, want)
		}
	}

	offered, _ := svc.ListReportDatasets(adminCtx(t), types.ListReportDatasetsRequest{})
	var keys []string
	for _, d := range offered.Datasets {
		keys = append(keys, d.Key)
	}
	slices.Sort(keys)
	if want := []string{"expenses", "invoices", "sales"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("offered %v, want %v", keys, want)
	}
}

func TestRunReport_SalesNeedTheSaleGrantItself(t *testing.T) {
	// The till grant opens the sale list; it must not open the takings.
	svc, port := reportService(t, noViewOn{resources: []string{"sale"}})
	_, err := svc.RunReport(adminCtx(t), types.ReportSpec{Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}}})
	if apperr.HTTPStatus(err) != 403 || len(port.calls) != 0 {
		t.Fatalf("err = %v after %d reads, want 403 before any read", err, len(port.calls))
	}
}

func TestRunReport_TextAndReferenceFilters(t *testing.T) {
	svc, port := reportService(t, nil)
	_, err := svc.RunReport(adminCtx(t), types.ReportSpec{
		Dataset: "products", Measures: []types.ReportSpecMeasure{{Agg: "count"}},
		Filters: []types.ReportSpecFilter{
			{Field: "product_type", Op: "ne", Value: " Service "},
			{Field: "category_id", Op: "eq", Value: "c-1"},
			{Field: "brand_id", Op: "in", Values: []string{"b-1", "b-2"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	filters := port.calls[0].query.Filters
	// Not that text in any case, keeping records with none.
	if want := map[string]any{"$ine": "Service"}; !reflect.DeepEqual(filters["product_type"], want) {
		t.Errorf("type filter = %+v", filters["product_type"])
	}
	// A reference is matched as a plain value, the way the repository reads it.
	if filters["category_id"] != "c-1" {
		t.Errorf("category filter = %+v, want the bare id", filters["category_id"])
	}
	if want := map[string]any{"$in": []any{"b-1", "b-2"}}; !reflect.DeepEqual(filters["brand_id"], want) {
		t.Errorf("brand filter = %+v", filters["brand_id"])
	}
}

func TestRunReport_SaysWhenItAddsDifferentKindsOfRecord(t *testing.T) {
	sum := []types.ReportSpecMeasure{{Agg: "sum", Field: "amount"}}
	noted := func(spec types.ReportSpec) bool {
		svc, _ := reportService(t, nil)
		got, err := svc.RunReport(adminCtx(t), spec)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(got.Notes, func(n string) bool { return strings.Contains(n, "money in and money out together") })
	}
	if !noted(types.ReportSpec{Dataset: "payments", Measures: sum}) {
		t.Error("a sum over money in and out carried no warning")
	}
	for name, spec := range map[string]types.ReportSpec{
		"filtered to one direction": {Dataset: "payments", Measures: sum, Filters: []types.ReportSpecFilter{{Field: "direction", Op: "eq", Value: "in"}}},
		"kept apart by direction":   {Dataset: "payments", Measures: sum, Columns: []types.ReportSpecColumn{{Field: "direction"}}},
		"only counted":              {Dataset: "payments", Measures: []types.ReportSpecMeasure{{Agg: "count"}}},
		"a list":                    {Dataset: "payments", Columns: []types.ReportSpecColumn{{Field: "payment_method"}, {Field: "amount"}}},
	} {
		if noted(spec) {
			t.Errorf("%s: warned without cause", name)
		}
	}
}

func TestRunReport_NoTotalAcrossCurrencies(t *testing.T) {
	svc, port := reportService(t, nil)
	port.answer = func(call reportCall) []map[string]any {
		if isGrouped(call) {
			return []map[string]any{{"currency": "USD", "sum_total": 180.0}, {"currency": "EUR", "sum_total": 20.0}}
		}
		return []map[string]any{{"sum_total": 200.0}}
	}
	got, err := svc.RunReport(adminCtx(t), types.ReportSpec{
		Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "currency"}},
		Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals != nil || len(port.calls) != 1 {
		t.Errorf("totals = %+v after %d reads; dollars and euros have no sum", got.Totals, len(port.calls))
	}
}

func TestRunReport_ADefaultAppliesEvenWhenItsFieldIsHidden(t *testing.T) {
	svc, port := reportService(t, hiddenField{field: "status"})
	got, err := svc.RunReport(adminCtx(t), types.ReportSpec{Dataset: "sales", Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}}})
	if err != nil {
		t.Fatal(err)
	}
	if port.calls[0].query.Filters["status"] == nil || len(got.Notes) == 0 {
		t.Errorf("filters %+v, notes %q: voided sales would be counted for a role that cannot see the status", port.calls[0].query.Filters, got.Notes)
	}
}

// hiddenField is a role that may not read one field.
type hiddenField struct {
	permissiveDashAuth
	field string
}

func (h hiddenField) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range item {
		if k != h.field {
			out[k] = v
		}
	}
	return out
}

func TestRunReport_OrdersAReferenceColumnByName(t *testing.T) {
	answer := func(call reportCall) []map[string]any {
		if !isGrouped(call) {
			return nil
		}
		return []map[string]any{{"supplier_id": "v-1", "sum_total": 5.0}, {"supplier_id": "v-2", "sum_total": 9.0}, {"supplier_id": "v-3", "sum_total": 1.0}}
	}
	vendors := map[string][]map[string]any{"Vendor": {{"id": "v-1", "name": "Zed Paper"}, {"id": "v-2", "name": "nile Ink"}, {"id": "v-3", "name": "Atlas"}}}
	spec := types.ReportSpec{
		Dataset: "purchase_orders", Columns: []types.ReportSpecColumn{{Field: "supplier_id"}},
		Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}}, Sort: []types.ReportSpecSort{{By: "supplier_id"}},
	}

	svc, port := reportService(t, nil)
	port.answer, port.records = answer, vendors
	got, err := svc.RunReport(adminCtx(t), spec)
	if err != nil {
		t.Fatal(err)
	}
	var names []any
	for _, row := range got.Rows {
		names = append(names, row["supplier_id"])
	}
	if want := []any{"Atlas", "nile Ink", "Zed Paper"}; !reflect.DeepEqual(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}

	// A cut list cannot be put in order of names it never fetched: it says so.
	spec.Limit = 2
	svc, port = reportService(t, nil)
	port.answer, port.records = answer, vendors
	cut, err := svc.RunReport(adminCtx(t), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !cut.Truncated || !slices.ContainsFunc(cut.Notes, func(n string) bool { return strings.Contains(n, "not the first by name") }) {
		t.Errorf("truncated %v, notes %q", cut.Truncated, cut.Notes)
	}
}

func TestListReportFieldValues_NotForAFieldThatDiffersOnEveryRecord(t *testing.T) {
	svc, port := reportService(t, nil)
	if _, err := svc.ListReportFieldValues(adminCtx(t), types.ReportFieldValuesRequest{Dataset: "sales", Field: "sale_number"}); apperr.HTTPStatus(err) != 422 || len(port.calls) != 0 {
		t.Errorf("err = %v after %d reads, want 422 before any read", err, len(port.calls))
	}
}
