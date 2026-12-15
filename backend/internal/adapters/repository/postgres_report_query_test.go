package repository

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakeReportTable map[string]string

func (t fakeReportTable) hasColumn(column string) bool { _, ok := t[column]; return ok }

func (t fakeReportTable) columnType(column string) (string, error) {
	kind, ok := t[column]
	if !ok {
		return "", errors.New("no such column")
	}
	return kind, nil
}

var salesTable = fakeReportTable{
	"id":            "text",
	"customer_name": "text",
	"status":        "text",
	"total":         "numeric",
	"tax":           "numeric",
	"sale_date":     "timestamp with time zone",
	"due_day":       "date",
	"password_hash": "text",
}

func sum(field, alias string) plugincaps.AggregationOption {
	return plugincaps.AggregationOption{Field: field, Type: "sum", Alias: alias}
}

func TestBuildReportSQL_GroupsSortsAndCutsDatesInTheCompanyZone(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Columns: []plugincaps.ReportColumn{{Field: "sale_date", DateBucket: "Month"}, {Field: "customer_name"}},
		Aggregations: []plugincaps.AggregationOption{
			sum("total", "revenue"),
			{Type: "count", Alias: "sales"},
			{Field: "total", Type: "avg", Alias: "average"},
		},
		Sort: []plugincaps.ReportSort{{Key: "revenue", Desc: true}},
	}, salesTable, "Africa/Cairo", 4)
	if err != nil {
		t.Fatal(err)
	}
	// A moment kept as midnight UTC is a calendar date and stays that date;
	// any other falls on a day of the company's zone.
	wantSelect := `to_char(date_trunc('month', (CASE WHEN ("sale_date" AT TIME ZONE 'UTC')::time = TIME '00:00' ` +
		`THEN "sale_date" AT TIME ZONE 'UTC' ELSE "sale_date" AT TIME ZONE $4::text END)), 'YYYY-MM-DD') AS "sale_date", ` +
		`"customer_name" AS "customer_name", COALESCE(SUM("total"), 0) AS "revenue", COUNT(*) AS "sales", AVG("total") AS "average"`
	if got.selectList != wantSelect {
		t.Errorf("select list\n got %s\nwant %s", got.selectList, wantSelect)
	}
	if got.groupBy != " GROUP BY 1, 2" {
		t.Errorf("group by = %q", got.groupBy)
	}
	// The asked-for order first, then every column, so a cut list is stable.
	if got.orderBy != " ORDER BY 3 DESC NULLS LAST, 1 ASC NULLS LAST, 2 ASC NULLS LAST" {
		t.Errorf("order by = %q", got.orderBy)
	}
	if !reflect.DeepEqual(got.args, []any{"Africa/Cairo"}) {
		t.Errorf("args = %v, want the time zone as the one parameter after the filters'", got.args)
	}
}

func TestBuildReportSQL_ADateColumnIsNotShiftedByTheZone(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Columns:      []plugincaps.ReportColumn{{Field: "due_day", DateBucket: "quarter"}},
		Aggregations: []plugincaps.AggregationOption{sum("total", "due")},
	}, salesTable, "UTC", 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := `to_char(date_trunc('quarter', "due_day"), 'YYYY-MM-DD') AS "due_day", COALESCE(SUM("total"), 0) AS "due"`; got.selectList != want {
		t.Errorf("select list\n got %s\nwant %s", got.selectList, want)
	}
	if len(got.args) != 0 {
		t.Errorf("args = %v: a date has no time zone to convert", got.args)
	}
}

func TestBuildReportSQL_DayFiltersAreWholeCalendarDays(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Columns:      []plugincaps.ReportColumn{{Field: "sale_date", DateBucket: "day"}},
		Aggregations: []plugincaps.AggregationOption{sum("total", "revenue")},
		Days: []plugincaps.ReportDays{
			{Field: "sale_date", From: " 2026-02-01 ", To: "2026-02-28"},
			{Field: "due_day", To: "2026-03-31"},
		},
	}, salesTable, "America/New_York", 3)
	if err != nil {
		t.Fatal(err)
	}
	day := `(CASE WHEN ("sale_date" AT TIME ZONE 'UTC')::time = TIME '00:00' THEN "sale_date" AT TIME ZONE 'UTC' ELSE "sale_date" AT TIME ZONE $3::text END)`
	want := []string{
		"(" + day + ")::date >= $4::date",
		// A bound the index on the column can serve; the test above is exact.
		`"sale_date" >= ($4::date - 2)`,
		"(" + day + ")::date <= $5::date",
		`"sale_date" < ($5::date + 3)`,
		`("due_day")::date <= $6::date`,
	}
	if !reflect.DeepEqual(got.where, want) {
		t.Errorf("where =\n%s\nwant\n%s", strings.Join(got.where, "\n"), strings.Join(want, "\n"))
	}
	// The zone is one parameter however often it is used.
	if !reflect.DeepEqual(got.args, []any{"America/New_York", "2026-02-01", "2026-02-28", "2026-03-31"}) {
		t.Errorf("args = %v", got.args)
	}

	for name, days := range map[string]plugincaps.ReportDays{
		"a day that is not one":   {Field: "sale_date", From: "last week"},
		"a field that is no date": {Field: "status", From: "2026-01-01"},
		"an unknown field":        {Field: "shipped_on", To: "2026-01-01"},
		"an injected field":       {Field: `sale_date"); DROP TABLE sales; --`, To: "2026-01-01"},
	} {
		_, err := buildReportSQL(plugincaps.ReportQuery{
			Aggregations: []plugincaps.AggregationOption{sum("total", "revenue")}, Days: []plugincaps.ReportDays{days},
		}, salesTable, "UTC", 1)
		if apperr.HTTPStatus(err) != 400 {
			t.Errorf("%s: err = %v, want 400", name, err)
		}
	}
}

func TestBuildReportSQL_PlainRowsAreNotGroupedAndEndOnTheID(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Columns: []plugincaps.ReportColumn{{Field: "customer_name"}, {Field: "total"}},
		Sort:    []plugincaps.ReportSort{{Key: "total", Desc: true}, {Key: "total"}},
	}, salesTable, "UTC", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.groupBy != "" {
		t.Errorf("plain rows grouped: %q", got.groupBy)
	}
	if got.orderBy != ` ORDER BY 2 DESC NULLS LAST, 1 ASC NULLS LAST, "id" ASC` {
		t.Errorf("order by = %q", got.orderBy)
	}
}

func TestBuildReportSQL_ATotalHasNoGroupOrOrder(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Aggregations: []plugincaps.AggregationOption{sum("total", "revenue")},
	}, salesTable, "UTC", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.groupBy != "" || got.orderBy != "" {
		t.Errorf("group by %q, order by %q", got.groupBy, got.orderBy)
	}
}

func TestBuildReportSQL_RefusesWhatItCannotName(t *testing.T) {
	tooMany := make([]plugincaps.ReportColumn, reportMaxOutputs+1)
	for i := range tooMany {
		tooMany[i] = plugincaps.ReportColumn{Field: "status"}
	}
	cases := map[string]plugincaps.ReportQuery{
		"nothing to show":         {},
		"too many outputs":        {Columns: tooMany},
		"unknown column":          {Columns: []plugincaps.ReportColumn{{Field: "margin"}}},
		"injection in a column":   {Columns: []plugincaps.ReportColumn{{Field: `total"; DROP TABLE sales; --`}}},
		"secret column":           {Columns: []plugincaps.ReportColumn{{Field: "password_hash"}}},
		"column twice":            {Columns: []plugincaps.ReportColumn{{Field: "status"}, {Field: "status"}}},
		"unknown bucket":          {Columns: []plugincaps.ReportColumn{{Field: "sale_date", DateBucket: "fortnight"}}},
		"bucket of a non-date":    {Columns: []plugincaps.ReportColumn{{Field: "status", DateBucket: "month"}}},
		"unknown aggregation":     {Aggregations: []plugincaps.AggregationOption{{Field: "total", Type: "median", Alias: "m"}}},
		"aggregation of nothing":  {Aggregations: []plugincaps.AggregationOption{{Type: "sum", Alias: "m"}}},
		"aggregation of unknown":  {Aggregations: []plugincaps.AggregationOption{sum("margin", "m")}},
		"measure without a name":  {Aggregations: []plugincaps.AggregationOption{sum("total", "")}},
		"injection in an alias":   {Aggregations: []plugincaps.AggregationOption{sum("total", `x" FROM users --`)}},
		"measure named as column": {Columns: []plugincaps.ReportColumn{{Field: "status"}}, Aggregations: []plugincaps.AggregationOption{sum("total", "status")}},
		"sort by something else":  {Columns: []plugincaps.ReportColumn{{Field: "status"}}, Sort: []plugincaps.ReportSort{{Key: "total"}}},
	}
	for name, query := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := buildReportSQL(query, salesTable, "UTC", 1)
			if err == nil {
				t.Fatalf("built %+v", got)
			}
			if apperr.HTTPStatus(err) != 400 {
				t.Errorf("status = %d (%v), want 400", apperr.HTTPStatus(err), err)
			}
		})
	}
}

func TestBuildReportSQL_WritesOnlyCheckedIdentifiers(t *testing.T) {
	got, err := buildReportSQL(plugincaps.ReportQuery{
		Columns:      []plugincaps.ReportColumn{{Field: " status "}},
		Aggregations: []plugincaps.AggregationOption{{Field: "*", Type: " Count ", Alias: "rows"}},
	}, salesTable, "UTC", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.selectList != `"status" AS "status", COUNT(*) AS "rows"` {
		t.Errorf("select list = %s", got.selectList)
	}
	if strings.ContainsAny(got.selectList+got.groupBy+got.orderBy, ";'") {
		t.Errorf("unexpected characters in %+v", got)
	}
}
