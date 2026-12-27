package service

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// reportPlan is a spec checked against its dataset and turned into a query.
type reportPlan struct {
	dataset reportDataset
	spec    types.ReportSpec
	query   plugincaps.ReportQuery
	columns []types.ReportColumn
	notes   []string
	// filtered are the fields the report itself filters on.
	filtered map[string]bool
}

func measureKey(m types.ReportSpecMeasure) string {
	if m.Agg == "count" {
		return "count"
	}
	return m.Agg + "_" + m.Field
}

func measureTitle(m types.ReportSpecMeasure, f reportField) string {
	if m.Agg == "count" {
		return "Records"
	}
	lower := strings.ToLower(f.title[:1]) + f.title[1:]
	switch m.Agg {
	case "avg":
		return "Average " + lower
	case "min":
		return "Lowest " + lower
	case "max":
		return "Highest " + lower
	default:
		return f.title
	}
}

// filterValue turns a filter's text into the value the field compares with.
func filterValue(f reportField, raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if utf8.RuneCountInString(raw) > reportMaxValueRunes {
		return nil, apperr.Validation(fmt.Sprintf("a value to filter %s on is longer than %d characters", f.title, reportMaxValueRunes))
	}
	switch f.kind {
	case reportNumber, reportMoney:
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, apperr.Validation(fmt.Sprintf("%s is a number; %q is not one", f.title, raw))
		}
		return n, nil
	case reportBoolean:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, apperr.Validation(fmt.Sprintf("%s is true or false, not %q", f.title, raw))
		}
		return b, nil
	default:
		return raw, nil
	}
}

// fieldFilters collects the comparisons on each field. A field compared
// twice the same way (two "eq") is a mistake, not a wider match.
type fieldFilters map[string]map[string]any

func (ff fieldFilters) add(field, op string, value any) error {
	if ff[field] == nil {
		ff[field] = map[string]any{}
	}
	if _, twice := ff[field][op]; twice {
		return apperr.Validation(fmt.Sprintf("the report filters %s the same way twice", field))
	}
	ff[field][op] = value
	return nil
}

// dayRanges collects the calendar days each date field is bounded to.
type dayRanges map[string]*plugincaps.ReportDays

func (dr dayRanges) bound(field, from, to string) error {
	days := dr[field]
	if days == nil {
		days = &plugincaps.ReportDays{Field: field}
		dr[field] = days
	}
	if (from != "" && days.From != "") || (to != "" && days.To != "") {
		return apperr.Validation(fmt.Sprintf("the report bounds %s the same way twice", field))
	}
	if from != "" {
		days.From = from
	}
	if to != "" {
		days.To = to
	}
	if days.From != "" && days.To != "" && days.To < days.From {
		return apperr.Validation("the period ends before it starts")
	}
	return nil
}

func parseReportDay(value, what string) (time.Time, error) {
	day, err := time.Parse(reportDayLayout, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, apperr.Validation(fmt.Sprintf("%s must be a day written YYYY-MM-DD, not %q", what, value))
	}
	return day, nil
}

// addDate bounds a date field to whole calendar days.
func (dr dayRanges) addDate(f reportField, filter types.ReportSpecFilter) error {
	day, err := parseReportDay(filter.Value, f.title)
	if err != nil {
		return err
	}
	at := func(offset int) string { return day.AddDate(0, 0, offset).Format(reportDayLayout) }
	switch strings.ToLower(strings.TrimSpace(filter.Op)) {
	case "eq":
		return dr.bound(f.name, at(0), at(0))
	case "gte":
		return dr.bound(f.name, at(0), "")
	case "gt":
		return dr.bound(f.name, at(1), "")
	case "lte":
		return dr.bound(f.name, "", at(0))
	case "lt":
		return dr.bound(f.name, "", at(-1))
	}
	return apperr.Validation(fmt.Sprintf("%s is a date: compare it with eq, gt, gte, lt or lte", f.title))
}

func (ff fieldFilters) addSpec(f reportField, filter types.ReportSpecFilter) error {
	op := strings.ToLower(strings.TrimSpace(filter.Op))
	reference := f.refEntity != ""
	if op == "in" {
		switch {
		case len(filter.Values) == 0:
			return apperr.Validation(fmt.Sprintf("an \"in\" filter on %s needs its values", f.title))
		case len(filter.Values) > reportMaxInValues:
			return apperr.Validation(fmt.Sprintf("an \"in\" filter on %s takes at most %d values", f.title, reportMaxInValues))
		}
		values := make([]any, 0, len(filter.Values))
		for _, raw := range filter.Values {
			value, err := filterValue(f, raw)
			if err != nil {
				return err
			}
			values = append(values, value)
		}
		return ff.add(f.name, "$in", values)
	}
	value, err := filterValue(f, filter.Value)
	if err != nil {
		return err
	}
	ordered := f.kind == reportNumber || f.kind == reportMoney
	switch {
	case reference && op == "eq":
		// The repository reads some references in its own way (a product's
		// category also matches its secondary categories): a plain value
		// takes that path, an operator would not.
		if ff[f.name] != nil {
			return apperr.Validation(fmt.Sprintf("the report filters %s the same way twice", f.name))
		}
		ff[f.name] = map[string]any{"": value}
		return nil
	case reference:
		return apperr.Validation(fmt.Sprintf("%s can be filtered with eq or in", f.title))
	case op == "eq" && f.kind == reportText:
		// Text is matched as people type it: "cash" finds "Cash".
		return ff.add(f.name, "$ieq", value)
	case op == "ne" && f.kind == reportText:
		// Not that text, in any case; a record with no value is kept.
		return ff.add(f.name, "$ine", value)
	case op == "eq":
		return ff.add(f.name, "$eq", value)
	case op == "ne":
		return ff.add(f.name, "$ne", value)
	case ordered && slices.Contains([]string{"gt", "gte", "lt", "lte"}, op):
		return ff.add(f.name, "$"+op, value)
	}
	return apperr.Validation(fmt.Sprintf("%s cannot be filtered with %q", f.title, filter.Op))
}

// plan checks a spec against its dataset and the caller's readable fields
// and builds the query. It refuses what it cannot run as asked: a report
// that quietly dropped a filter or a column would be a different report.
func (s *ReportService) plan(ctx context.Context, spec types.ReportSpec, loc *time.Location, companyID string) (reportPlan, error) {
	d, ok := reportDatasetByKey(strings.TrimSpace(spec.Dataset))
	if !ok {
		keys := make([]string, len(reportDatasets))
		for i, dataset := range reportDatasets {
			keys[i] = dataset.key
		}
		return reportPlan{}, apperr.Validation(fmt.Sprintf("unknown report dataset %q (one of %s)", spec.Dataset, strings.Join(keys, ", ")))
	}
	if err := s.mayRead(ctx, d.entity); err != nil {
		return reportPlan{}, err
	}
	if err := s.ownRecordsOnly(ctx, d, companyID); err != nil {
		return reportPlan{}, err
	}
	readable := s.readable(ctx, d)
	field := func(name string) (reportField, error) {
		f, known := d.field(strings.TrimSpace(name))
		if !known {
			return reportField{}, apperr.Validation(fmt.Sprintf("%s has no field %q. Take it out of the report, or choose another.", d.title, name))
		}
		if !readable[f.name] {
			return reportField{}, apperr.Forbidden(fmt.Sprintf("field %s is not readable", f.name))
		}
		return f, nil
	}

	plan := reportPlan{dataset: d, spec: types.ReportSpec{Dataset: d.key}}
	summary := len(spec.Measures) > 0
	switch {
	case !summary && len(spec.Columns) == 0:
		return reportPlan{}, apperr.Validation("a report needs at least one column or measure")
	case summary && len(spec.Columns) > reportMaxGroups:
		return reportPlan{}, apperr.Validation(fmt.Sprintf("a summary is grouped by at most %d columns", reportMaxGroups))
	case len(spec.Columns) > reportMaxColumns:
		return reportPlan{}, apperr.Validation(fmt.Sprintf("a report has at most %d columns", reportMaxColumns))
	case len(spec.Measures) > reportMaxMeasures:
		return reportPlan{}, apperr.Validation(fmt.Sprintf("a report has at most %d measures", reportMaxMeasures))
	case len(spec.Filters) > reportMaxFilters:
		return reportPlan{}, apperr.Validation(fmt.Sprintf("a report has at most %d filters", reportMaxFilters))
	}

	outputs := map[string]bool{}
	shown := map[string]bool{}
	firstBucket := ""
	for _, col := range spec.Columns {
		f, err := field(col.Field)
		if err != nil {
			return reportPlan{}, err
		}
		if outputs[f.name] {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("%s is a column twice", f.title))
		}
		bucket := strings.ToLower(strings.TrimSpace(col.Bucket))
		switch {
		case bucket != "" && f.kind != reportDate:
			return reportPlan{}, apperr.Validation(fmt.Sprintf("%s is not a date, so it has no %s", f.title, bucket))
		case bucket != "" && !slices.Contains(reportBuckets, bucket):
			return reportPlan{}, apperr.Validation(fmt.Sprintf("unknown period %q (one of %s)", col.Bucket, strings.Join(reportBuckets, ", ")))
		case bucket != "" && !summary:
			return reportPlan{}, apperr.Validation("a list shows each record's own date; periods belong to a summary")
		case bucket == "" && summary && f.kind == reportDate:
			// Grouping by the moment itself would give a row per record.
			bucket = "day"
		}
		if bucket != "" && firstBucket == "" {
			firstBucket = f.name
		}
		outputs[f.name], shown[f.name] = true, true
		plan.spec.Columns = append(plan.spec.Columns, types.ReportSpecColumn{Field: f.name, Bucket: bucket})
		// A list shows a date as its day on the company's calendar.
		read := bucket
		if f.kind == reportDate && read == "" {
			read = "day"
		}
		plan.query.Columns = append(plan.query.Columns, plugincaps.ReportColumn{Field: f.name, DateBucket: read})
		plan.columns = append(plan.columns, types.ReportColumn{Key: f.name, Title: f.title, Kind: f.kind, Role: "column", Bucket: read})
	}
	for _, m := range spec.Measures {
		measure := types.ReportSpecMeasure{Agg: strings.ToLower(strings.TrimSpace(m.Agg))}
		column := types.ReportColumn{Kind: reportNumber, Role: "measure"}
		var f reportField
		switch measure.Agg {
		case "count":
		case "sum", "avg", "min", "max":
			var err error
			if f, err = field(m.Field); err != nil {
				return reportPlan{}, err
			}
			if !f.measure {
				return reportPlan{}, apperr.Validation(fmt.Sprintf("%s is not a number, so it has no %s", f.title, measure.Agg))
			}
			measure.Field, column.Kind = f.name, f.kind
		default:
			return reportPlan{}, apperr.Validation(fmt.Sprintf("unknown measure %q (sum, avg, min, max or count)", m.Agg))
		}
		key := measureKey(measure)
		if outputs[key] {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("the measure %s is in the report twice", key))
		}
		outputs[key] = true
		column.Key, column.Title = key, measureTitle(measure, f)
		plan.spec.Measures = append(plan.spec.Measures, measure)
		plan.query.Aggregations = append(plan.query.Aggregations, plugincaps.AggregationOption{Field: measure.Field, Type: measure.Agg, Alias: key})
		plan.columns = append(plan.columns, column)
	}

	filters := fieldFilters{}
	days := dayRanges{}
	for _, filter := range spec.Filters {
		f, err := field(filter.Field)
		if err != nil {
			return reportPlan{}, err
		}
		if f.kind == reportDate {
			err = days.addDate(f, filter)
		} else {
			err = filters.addSpec(f, filter)
		}
		if err != nil {
			return reportPlan{}, err
		}
		plan.spec.Filters = append(plan.spec.Filters, types.ReportSpecFilter{
			Field: f.name, Op: strings.ToLower(strings.TrimSpace(filter.Op)), Value: strings.TrimSpace(filter.Value), Values: filter.Values,
		})
	}

	if from, to := strings.TrimSpace(spec.DateFrom), strings.TrimSpace(spec.DateTo); from != "" || to != "" {
		name := strings.TrimSpace(spec.DateField)
		if name == "" {
			name = d.dateField
		}
		if name == "" {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("%s has no date to take a period by", d.title))
		}
		f, err := field(name)
		if err != nil {
			return reportPlan{}, err
		}
		if f.kind != reportDate {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("%s is not a date, so a period cannot go by it", f.title))
		}
		if days[f.name] != nil {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("the report has a period by %s and a filter on it; keep one", f.title))
		}
		for what, value := range map[string]string{"date_from": from, "date_to": to} {
			if value == "" {
				continue
			}
			if _, err := parseReportDay(value, what); err != nil {
				return reportPlan{}, err
			}
		}
		if err := days.bound(f.name, from, to); err != nil {
			return reportPlan{}, err
		}
		plan.spec.DateFrom, plan.spec.DateTo, plan.spec.DateField = from, to, f.name
	}

	for _, def := range d.defaults {
		// A default applies whether or not the role may read its field: it
		// shows none of the field's values, and without it the figures would
		// quietly take in what every other reader's leave out.
		if filters[def.field] != nil || shown[def.field] {
			continue
		}
		if ops, isOps := def.filter.(map[string]any); isOps {
			filters[def.field] = ops
		} else {
			filters[def.field] = map[string]any{"$eq": def.filter}
		}
		plan.notes = append(plan.notes, def.note)
	}

	plan.query.Filters = make(map[string]any, len(filters))
	for name, ops := range filters {
		if value, plain := ops[""]; plain {
			plan.query.Filters[name] = value
			continue
		}
		plan.query.Filters[name] = ops
	}
	for _, name := range slices.Sorted(maps.Keys(days)) {
		plan.query.Days = append(plan.query.Days, *days[name])
	}
	plan.filtered = make(map[string]bool, len(filters))
	for name := range filters {
		plan.filtered[name] = true
	}

	for _, order := range spec.Sort {
		by := strings.TrimSpace(order.By)
		if !outputs[by] {
			return reportPlan{}, apperr.Validation(fmt.Sprintf("a report is sorted by one of its own columns or measures, not %q", order.By))
		}
		plan.spec.Sort = append(plan.spec.Sort, types.ReportSpecSort{By: by, Desc: order.Desc})
	}
	if len(plan.spec.Sort) == 0 {
		switch {
		case firstBucket != "":
			// A trend reads in the order of time.
			plan.spec.Sort = []types.ReportSpecSort{{By: firstBucket}}
		case summary && len(plan.spec.Columns) > 0:
			plan.spec.Sort = []types.ReportSpecSort{{By: measureKey(plan.spec.Measures[0]), Desc: true}}
		}
	}
	for _, order := range plan.spec.Sort {
		plan.query.Sort = append(plan.query.Sort, plugincaps.ReportSort{Key: order.By, Desc: order.Desc})
	}

	plan.spec.Limit = spec.Limit
	if plan.spec.Limit <= 0 {
		plan.spec.Limit = reportDefaultLimit
	}
	plan.spec.Limit = min(plan.spec.Limit, reportMaxLimit)
	plan.query.TimeZone = loc.String()
	return plan, nil
}
