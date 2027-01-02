package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// maxWidgetGroups is the most pivot groups or series days one totals query
// reads; a widget with more answers rows instead.
const maxWidgetGroups = 1000

// maxKPIGridMetrics is how many metrics a KPI grid shows.
const maxKPIGridMetrics = 6

// queryWidgetTotals answers a KPI grid, a pivot or a time series with totals
// over every matching row: the row list such a widget used to add up stops at
// its page size. ok is false when the totals cannot be read this way, and the
// caller answers rows as before.
//
// Only a real column of one plain value that the caller's role may read is
// grouped by, and only a readable number is added up. Any other field adds
// nothing to a total and groups nothing, exactly as when it was missing from
// the rows: a group key is returned as stored, so a payload column would hand
// back the fields the role's rules strip from a row.
func (s *DefaultConfigService) queryWidgetTotals(ctx context.Context, widgetType, tenantID, companyID, entity string, config map[string]any) (types.QueryWidgetDataResponse, bool, error) {
	cols := s.widgetColumns(ctx, entity)
	if err := cols.refuse(config); err != nil {
		return types.QueryWidgetDataResponse{}, false, err
	}
	value := widgetValueField(config)
	agg, _ := config["agg"].(string)
	agg = strings.ToLower(strings.TrimSpace(agg))
	if agg != "" {
		switch agg {
		case "count", "sum", "avg", "min", "max":
		default:
			return types.QueryWidgetDataResponse{}, false, apperr.Validation("unsupported aggregation " + agg)
		}
	}
	group := ""
	if widgetType == "pivot-chart" {
		for _, name := range pivotGroupFields(config) {
			if cols.scalar(name) {
				group = name
				break
			}
		}
	}
	// How many documents stand in each status: every status is asked for.
	byStatus := group == "status" && (agg == "" || agg == "count")
	filters, err := s.widgetFilters(ctx, companyID, entity, config, cols, !byStatus)
	if err != nil {
		return types.QueryWidgetDataResponse{}, false, err
	}
	answer := func(data any) (types.QueryWidgetDataResponse, bool, error) {
		return types.QueryWidgetDataResponse{Data: data}, true, nil
	}
	listRows := func(step string, err error) (types.QueryWidgetDataResponse, bool, error) {
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "dashboard.widget.totals_unavailable",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureStep, step),
				slog.String("entity", entity),
				slog.String("widget_type", widgetType),
			)
		}
		return types.QueryWidgetDataResponse{}, false, nil
	}
	reader, ok := s.crudPort.(plugincaps.ReportReader)
	if cols.types == nil || !ok {
		return listRows("columns", cols.err)
	}
	// The reader refuses a read outside the caller's tenant and company, and
	// a filter on a column the entity does not have.
	query := plugincaps.ReportQuery{
		Filters:      filters,
		Aggregations: []plugincaps.AggregationOption{{Type: "COUNT", Alias: totalCountAlias}},
		Limit:        maxWidgetGroups,
	}

	window, _, revenue := s.saleRevenueWindow(ctx, tenantID, companyID, entity, widgetType, config)
	switch widgetType {
	case "kpi-grid":
		aliases := map[string]string{}
		for i, field := range kpiGridSumFields(config) {
			if !cols.number(field) {
				continue
			}
			aliases[field] = fmt.Sprintf("sum_%d", i)
			query.Aggregations = append(query.Aggregations, plugincaps.AggregationOption{Field: field, Type: "SUM", Alias: aliases[field]})
		}
		totals, err := reader.QueryReport(ctx, entity, query)
		if err != nil || len(totals) != 1 {
			return listRows("sum", err)
		}
		sums := map[string]any{}
		for field, alias := range aliases {
			sums[field] = floatOf(totals[0][alias])
		}
		count := int64(floatOf(totals[0][totalCountAlias]))
		if revenue {
			sold, err := s.metrics.SalesWindowTotals(ctx, window)
			if err != nil {
				return types.QueryWidgetDataResponse{}, false, err
			}
			count = sold.Count
			if _, shown := sums["total"]; shown {
				sums["total"] = sold.Net
			}
		}
		return answer(map[string]any{"count": count, "sums": sums})

	case "pivot-chart":
		if revenue && group != "" && !byStatus {
			sold, err := s.metrics.RevenueBySaleField(ctx, window, group, maxWidgetGroups)
			if err != nil || len(sold) >= maxWidgetGroups {
				return listRows("revenue", err)
			}
			groups := make([]map[string]any, 0, len(sold))
			for _, g := range sold {
				groups = append(groups, map[string]any{"key": g.Key, "count": float64(g.Transactions), "sum": g.Net})
			}
			return answer(map[string]any{"groups": groups})
		}
		if group != "" {
			query.Columns = []plugincaps.ReportColumn{{Field: group}}
		}
		if agg != "" && agg != "count" && cols.number(value) {
			aggType := strings.ToUpper(agg)
			if agg == "avg" {
				aggType = "SUM"
			}
			query.Aggregations = append(query.Aggregations, plugincaps.AggregationOption{Field: value, Type: aggType, Alias: totalSumAlias})
		}
		totals, err := reader.QueryReport(ctx, entity, query)
		if err != nil || len(totals) >= maxWidgetGroups {
			return listRows("group", err)
		}
		groups := make([]map[string]any, 0, len(totals))
		for _, row := range totals {
			count := floatOf(row[totalCountAlias])
			if count == 0 {
				continue
			}
			groups = append(groups, map[string]any{"key": row[group], "count": count, "sum": floatOf(row[totalSumAlias])})
		}
		return answer(map[string]any{"groups": groups})

	default:
		day, err := cols.dateField(config)
		if err != nil {
			return types.QueryWidgetDataResponse{}, false, err
		}
		if !cols.scalar(day) {
			return listRows("date_field", nil)
		}
		if agg == "" {
			agg = "sum"
		}
		if agg != "count" && cols.number(value) {
			query.Aggregations = append(query.Aggregations, plugincaps.AggregationOption{Field: value, Type: strings.ToUpper(agg), Alias: totalSumAlias})
		}
		// Days are the company's calendar days, the ones its period starts on.
		query.Columns = []plugincaps.ReportColumn{{Field: day, DateBucket: "day"}}
		query.TimeZone = companyTimezone(ctx, s.crudPort, companyID)
		totals, err := reader.QueryReport(ctx, entity, query)
		if err != nil || len(totals) >= maxWidgetGroups {
			return listRows("series", err)
		}
		points := []map[string]any{}
		for _, row := range totals {
			date, _ := row[day].(string)
			if date == "" {
				continue
			}
			count := floatOf(row[totalCountAlias])
			point := floatOf(row[totalSumAlias])
			if agg == "count" {
				point = count
			}
			points = append(points, map[string]any{"date": date, "value": point, "count": count})
		}
		return answer(points)
	}
}

const (
	totalCountAlias = "row_count"
	totalSumAlias   = "value_sum"
)

// widgetValueField is the field a pivot or a time series adds up.
func widgetValueField(config map[string]any) string {
	for _, key := range []string{"valueField", "value_field", "field"} {
		if name, _ := config[key].(string); strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	return "total"
}

// pivotGroupFields are the fields a pivot may group by, the configured one
// first, then the ones its rows fell back to.
func pivotGroupFields(config map[string]any) []string {
	var configured string
	if list, _ := config["rows"].([]any); len(list) > 0 {
		configured, _ = list[0].(string)
	}
	for _, key := range []string{"group_by", "statusField", "status_field"} {
		if strings.TrimSpace(configured) != "" {
			break
		}
		configured, _ = config[key].(string)
	}
	return []string{strings.TrimSpace(configured), "status", "category", "type", "name"}
}

// kpiGridSumFields are the fields a KPI grid's metrics add up or average.
func kpiGridSumFields(config map[string]any) []string {
	var fields []string
	metrics, _ := config["metrics"].([]any)
	for _, m := range metrics[:min(len(metrics), maxKPIGridMetrics)] {
		metric, _ := m.(map[string]any)
		field, _ := metric["field"].(string)
		agg, _ := metric["agg"].(string)
		if agg == "" || agg == "count" || !safeFilterKey(field) || slices.Contains(fields, field) {
			continue
		}
		fields = append(fields, field)
	}
	return fields
}

func floatOf(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	default:
		return 0
	}
}

// alertListConfig is an alert list's config with its status field named the
// way the row query reads it and its alert values as a filter on that field,
// so the rows that come back are the alerts and not the first rows of the
// entity. A value matches whatever its letter case: one value is compared
// without case, several are listed as typed, in lower case, in upper case and
// with each word capitalised.
func alertListConfig(config map[string]any) map[string]any {
	statusField, _ := config["statusField"].(string)
	if strings.TrimSpace(statusField) == "" {
		statusField, _ = config["status_field"].(string)
	}
	statusField = strings.TrimSpace(statusField)
	if statusField == "" {
		statusField = "status"
	}
	if !safeFilterKey(statusField) {
		return config
	}
	out := maps.CloneAny(config)
	out["statusField"] = statusField
	var typed []string
	list, _ := config["alert_values"].([]any)
	for _, item := range list {
		value, _ := item.(string)
		if value = strings.TrimSpace(value); value != "" && !slices.ContainsFunc(typed, func(seen string) bool { return strings.EqualFold(seen, value) }) {
			typed = append(typed, value)
		}
	}
	filters := map[string]any{}
	if extra, ok := config["filters"].(map[string]any); ok {
		filters = maps.CloneAny(extra)
	}
	if _, set := filters[statusField]; !set && len(typed) == 1 {
		filters[statusField] = map[string]any{"$ieq": typed[0]}
	} else if !set && len(typed) > 1 {
		var values []any
		for _, value := range typed {
			for _, v := range []string{value, strings.ToLower(value), strings.ToUpper(value), capitalised(value)} {
				if !slices.Contains(values, any(v)) {
					values = append(values, v)
				}
			}
		}
		filters[statusField] = map[string]any{"$in": values}
	}
	out["filters"] = filters
	return out
}

// capitalised is text with the first letter of each word in upper case and
// the rest in lower case ("in progress" and "IN_PROGRESS" as "In Progress"
// and "In_Progress").
func capitalised(text string) string {
	out := []rune(strings.ToLower(text))
	start := true
	for i, r := range out {
		if start {
			out[i] = unicode.ToUpper(r)
		}
		start = !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
	return string(out)
}
