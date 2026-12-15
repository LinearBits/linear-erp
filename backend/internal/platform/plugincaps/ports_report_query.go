package plugincaps

import "context"

// ReportColumn is one output column of a ReportQuery, read straight from the
// entity. With a DateBucket (day, week, month, quarter or year) the column is
// the first day of the period the value falls in, as YYYY-MM-DD.
type ReportColumn struct {
	Field      string
	DateBucket string
}

// ReportSort orders a ReportQuery by one of its outputs: a column's field or
// an aggregation's alias.
type ReportSort struct {
	Key  string
	Desc bool
}

// ReportDays keeps the rows whose date field falls on the calendar days From
// to To (YYYY-MM-DD, both included; either may be empty). A date kept as
// midnight UTC is that calendar date as written (date pickers store dates
// so); any other moment is the day it falls on in the query's time zone.
type ReportDays struct {
	Field string
	From  string
	To    string
}

// ReportQuery reads one entity as a table. Without aggregations it lists the
// columns row by row; with them it groups by the columns. Every aggregation
// needs an alias: it names the value in the rows.
type ReportQuery struct {
	Columns      []ReportColumn
	Aggregations []AggregationOption
	Filters      map[string]any
	Days         []ReportDays
	Sort         []ReportSort
	// Limit is the most rows to return (100 when not set, 1000 at most).
	Limit int32
	// TimeZone is the IANA zone date buckets and day filters are cut in; UTC
	// when empty.
	TimeZone string
}

// ReportReader is the CRUD port of a repository that can run a ReportQuery.
// The rows are scoped to the caller's tenant and company like any entity
// read. Unlike a list, a filter on a column the entity does not have is
// refused, not dropped: a report must not silently widen.
type ReportReader interface {
	QueryReport(ctx context.Context, entity string, query ReportQuery) ([]map[string]any, error)
}
