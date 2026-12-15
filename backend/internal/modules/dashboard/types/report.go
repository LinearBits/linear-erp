package types

import "context"

// ReportService runs ad hoc reports over the report datasets: tables and
// summaries of one kind of record, read as the signed-in user.
type ReportService interface {
	ListReportDatasets(ctx context.Context, req ListReportDatasetsRequest) (ListReportDatasetsResponse, error)
	RunReport(ctx context.Context, req ReportSpec) (ReportResult, error)
	ListReportFieldValues(ctx context.Context, req ReportFieldValuesRequest) (ReportFieldValuesResponse, error)
}

type ListReportDatasetsRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
}

// ReportDataset is one kind of record a report can be made from, with the
// fields the caller may read.
type ReportDataset struct {
	Key         string               `json:"key"`
	Title       string               `json:"title"`
	Description string               `json:"description"`
	DateField   string               `json:"date_field,omitempty"`
	Fields      []ReportDatasetField `json:"fields"`
}

// ReportDatasetField is a field of a dataset. Kind is text, number, money,
// date or boolean. A measure can be summed and averaged; every field can be
// listed, grouped by and filtered on.
type ReportDatasetField struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Help    string `json:"help,omitempty"`
	Measure bool   `json:"measure,omitempty"`
}

type ListReportDatasetsResponse struct {
	Datasets []ReportDataset `json:"datasets"`
}

// ReportSpec says what a report shows. With measures it is a summary: one
// row per combination of the columns (one row in all without columns).
// Without measures it lists the records, one row each.
type ReportSpec struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`

	Dataset  string              `json:"dataset"`
	Columns  []ReportSpecColumn  `json:"columns,omitempty"`
	Measures []ReportSpecMeasure `json:"measures,omitempty"`
	Filters  []ReportSpecFilter  `json:"filters,omitempty"`
	// DateFrom and DateTo bound the report to a period of whole days on the
	// company's calendar (YYYY-MM-DD, both included), by DateField or, when
	// that is empty, the dataset's own date.
	DateFrom  string           `json:"date_from,omitempty"`
	DateTo    string           `json:"date_to,omitempty"`
	DateField string           `json:"date_field,omitempty"`
	Sort      []ReportSpecSort `json:"sort,omitempty"`
	// Limit is the most rows to show: 100 when not set, 500 at most.
	Limit int `json:"limit,omitempty"`
}

// ReportSpecColumn is a field shown as a column. Bucket (day, week, month,
// quarter or year) turns a date into the period it falls in.
type ReportSpecColumn struct {
	Field  string `json:"field"`
	Bucket string `json:"bucket,omitempty"`
}

// ReportSpecMeasure is a figure worked out over the rows of a group: the
// sum, avg, min or max of a field, or the count of records (no field).
type ReportSpecMeasure struct {
	Agg   string `json:"agg"`
	Field string `json:"field,omitempty"`
}

// ReportSpecFilter keeps the records whose field compares to the value. Op is
// eq, ne, gt, gte, lt, lte or in ("in" takes Values). Values are written as
// text: numbers as digits, booleans as true or false, dates as YYYY-MM-DD.
type ReportSpecFilter struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// ReportSpecSort orders the rows by a column's field or a measure's key
// ("sum_total", "count").
type ReportSpecSort struct {
	By   string `json:"by"`
	Desc bool   `json:"desc,omitempty"`
}

// ReportColumn describes one column of a report's rows. Kind is text,
// number, money, date or boolean; Role is "column" or "measure".
type ReportColumn struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Role   string `json:"role"`
	Bucket string `json:"bucket,omitempty"`
}

type ReportResult struct {
	Dataset string         `json:"dataset"`
	Title   string         `json:"title"`
	Columns []ReportColumn `json:"columns"`
	// Rows are keyed by the columns' keys.
	Rows []map[string]any `json:"rows"`
	// Totals are a summary's measures over every matching record, whether or
	// not its row is shown.
	Totals map[string]any `json:"totals,omitempty"`
	// Truncated says more rows matched than Limit.
	Truncated bool `json:"truncated"`
	// Notes say what the reader should know to read the figures right: the
	// records left out by default, amounts in more than one currency.
	Notes    []string `json:"notes,omitempty"`
	TimeZone string   `json:"time_zone"`
	// Currency is the one currency every amount shown is in, when the
	// dataset records a currency per record and they all share it. With
	// MixedCurrencies the amounts are in more than one, each record in its
	// own. Neither is set for a dataset kept in the company currency.
	Currency        string `json:"currency,omitempty"`
	MixedCurrencies bool   `json:"mixed_currencies,omitempty"`
	// Spec is the report as it ran, with the defaults filled in. Running it
	// again gives the same report on the day's data.
	Spec ReportSpec `json:"spec"`
}

type ReportFieldValuesRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	Dataset   string `json:"dataset"`
	Field     string `json:"field"`
	Limit     int    `json:"limit,omitempty"`
}

// ReportFieldValue is one value a field takes and how many records have it.
// Label is the name of the record an id value points to.
type ReportFieldValue struct {
	Value any    `json:"value"`
	Label string `json:"label,omitempty"`
	Count int64  `json:"count"`
}

type ReportFieldValuesResponse struct {
	Values []ReportFieldValue `json:"values"`
	// Truncated says the field takes more values than were listed.
	Truncated bool `json:"truncated"`
}
