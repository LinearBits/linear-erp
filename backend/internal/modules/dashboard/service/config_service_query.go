package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultConfigService) QueryWidgetData(ctx context.Context, req types.QueryWidgetDataRequest) (types.QueryWidgetDataResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultConfigService.QueryWidgetData")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}

	switch req.WidgetTypeKey {
	case "financial-summary":
		// A statement is company-wide by nature; it cannot be cut down to
		// an "own records" caller's journal entries.
		if rowScope(ctx, s.auth, "JournalEntry", resolved.CompanyID) != nil || plugincaps.SeesPartOfCompany(ctx, s.auth, "journalentry") {
			return types.QueryWidgetDataResponse{}, apperr.Forbidden("financial statements are not available to roles limited to part of the company's records")
		}
		// The statement functions need journal entry rights; the widget reads
		// the same figures, so it needs them too (dashboard:view is not enough).
		if err := s.auth.CheckPermission(ctx, "journalentry", plugincaps.ActionView); err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		reportType, _ := req.Config["report_type"].(string)
		if reportType == "" {
			reportType = "profit_loss"
		}
		period, _ := req.Config["period"].(string)
		// The dashboard's own period: "30d" is the 30 company days ending
		// today (journals are dated by the company's accounting day, not the
		// UTC date), as on every other widget.
		start, end, _, _ := getPeriodRange(period, validitywindow.Location(companyTimezone(ctx, s.crudPort, resolved.CompanyID)))
		resp, err := s.reportsPort.GenerateStatement(ctx, plugincaps.FinancialStatementRequest{
			CompanyID:   resolved.CompanyID,
			ReportType:  reportType,
			PeriodStart: start,
			PeriodEnd:   end,
		})
		if err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		return types.QueryWidgetDataResponse{Data: resp.Data}, nil

	case "kpi-metric", "report-snapshot":
		entity, _ := req.Config["entity"].(string)
		if entity == "" {
			entity = "Sale"
		}
		period, _ := req.Config["period"].(string)
		if period == "" {
			period = "30d"
		}
		if entity == "Sale" && req.WidgetTypeKey == "report-snapshot" {
			return s.queryReportSnapshot(ctx, resolved.TenantID, resolved.CompanyID, period)
		}
		if err := s.authorizeWidgetEntity(ctx, entity); err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		return s.queryEntityAggregate(ctx, resolved.TenantID, resolved.CompanyID, entity, req.Config)

	case "chart-timeseries", "entity-list", "pivot-chart", "alert-list", "kpi-grid":
		entity, _ := req.Config["entity"].(string)
		if entity == "" {
			return types.QueryWidgetDataResponse{}, apperr.Validation("config.entity is required")
		}
		if err := s.authorizeWidgetEntity(ctx, entity); err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		if req.WidgetTypeKey == "chart-timeseries" && entity == "Sale" && resolved.CompanyID != "" {
			if scope, ok := s.revenueSeriesScope(ctx, resolved.CompanyID, req.Config); ok {
				// Same revenue definition as the KPI and sales widgets (net of
				// returns, company-timezone days, the caller's own sales for
				// "own records" roles), read live.
				tz := companyTimezone(ctx, s.crudPort, resolved.CompanyID)
				var start, end time.Time
				if period, _ := req.Config["period"].(string); period != "" {
					start, end, _, _ = getPeriodRange(period, validitywindow.Location(tz))
				} else {
					days := 30
					if l, ok := req.Config["limit"].(float64); ok && l > 0 {
						days = min(int(l), 366)
					}
					// The last `days` company calendar days, today included:
					// a rolling UTC window began mid-day and drew days+1 bars.
					end = time.Now().In(validitywindow.Location(tz))
					start = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location()).AddDate(0, 0, 1-days)
				}
				daily, err := s.metrics.DailyRevenue(ctx, repository.SalesWindow{
					TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, Start: start, End: end, TZ: tz, Scope: scope,
				})
				if err != nil {
					return types.QueryWidgetDataResponse{}, err
				}
				series := make([]map[string]any, 0, len(daily))
				for _, d := range daily {
					series = append(series, map[string]any{"date": d.Date, "value": d.Net})
				}
				return types.QueryWidgetDataResponse{Data: series}, nil
			}
		}
		config := req.Config
		switch req.WidgetTypeKey {
		case "kpi-grid", "pivot-chart", "chart-timeseries":
			if out, ok, err := s.queryWidgetTotals(ctx, req.WidgetTypeKey, resolved.CompanyID, entity, config); err != nil || ok {
				return out, err
			}
		case "alert-list":
			config = alertListConfig(config)
		}
		return s.queryEntityList(ctx, resolved.TenantID, resolved.CompanyID, entity, config)

	default:
		return types.QueryWidgetDataResponse{Data: map[string]any{}}, nil
	}
}

// revenueSeriesScope reports a Sale time series that is exactly the
// dashboard revenue (sum of sale totals by sale date, no extra filters), with
// the caller's sale row scope (nil for company-wide callers). Anything else,
// or a scope SQL cannot express, goes through the scoped entity list.
func (s *DefaultConfigService) revenueSeriesScope(ctx context.Context, companyID string, config map[string]any) (repository.RowScope, bool) {
	if agg, _ := config["agg"].(string); agg != "" && agg != "sum" {
		return nil, false
	}
	if field, _ := config["valueField"].(string); field != "" && field != "total" {
		return nil, false
	}
	if field, _ := config["dateField"].(string); field != "" && field != "created_at" && field != "sale_date" {
		return nil, false
	}
	if extra, _ := config["filters"].(map[string]any); len(extra) > 0 {
		return nil, false
	}
	return sqlRowScope(saleRowScope(ctx, s.auth, companyID))
}

// maxWidgetRows caps a widget list query.
const maxWidgetRows = 500

// widgetFilters are the rows a widget reads: its own filters, inside the
// caller's tenant, company and row scope, narrowed to the widget's period.
func (s *DefaultConfigService) widgetFilters(ctx context.Context, companyID, entity string, config map[string]any, cols widgetColumns) (map[string]any, error) {
	filters := map[string]any{}
	if extra, ok := config["filters"].(map[string]any); ok {
		sanitizeFilterKeys(extra)
		for k, v := range extra {
			filters[k] = v
		}
	}
	filters = enforceScopeFilters(ctx, entity, filters)
	filters = s.auth.ApplyDataScopeToFilters(ctx, entity, filters)
	if strings.EqualFold(entity, "Sale") {
		filters = withRowScope(filters, saleRowScope(ctx, s.auth, companyID))
	}
	if err := s.applyWidgetPeriodFilter(ctx, companyID, filters, config, cols); err != nil {
		return nil, err
	}
	return filters, nil
}

func (s *DefaultConfigService) queryEntityList(ctx context.Context, tenantID, companyID, entity string, config map[string]any) (types.QueryWidgetDataResponse, error) {
	cols := s.widgetColumns(ctx, entity)
	if err := cols.refuse(config); err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	filters, err := s.widgetFilters(ctx, companyID, entity, config, cols)
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	limit := int32(50)
	if l, ok := config["limit"].(float64); ok && l > 0 {
		limit = int32(min(l, maxWidgetRows))
	}
	// A widget names the columns it reads. Ask for them: a sale, invoice,
	// customer or purchase order row otherwise carries only its lean list
	// columns and any other configured column stays empty.
	if fields := widgetRowFields(config); len(fields) > 0 {
		filters["__fields"] = fields
	}
	// An entity list is in id order: "the last ten invoices" needs the
	// widget's sort, under the same allowlist as the entity's own list.
	sort, _ := config["sort"].(string)
	if by := strings.TrimLeft(strings.TrimSpace(sort), "+-"); !entitypolicy.IsAllowedSortField(entity, by) || !cols.named(by) {
		sort = ""
	}
	rows, err := s.crudPort.QueryEntityData(ctx, entity, plugincaps.QueryPageParams{Filters: filters, Sort: sort, Limit: limit})
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	// Same field-level read rules as an entity list.
	for i, row := range rows {
		rows[i] = s.auth.StripReadRestrictedFields(ctx, entity, row)
	}
	return types.QueryWidgetDataResponse{Data: rows}, nil
}

// widgetRowFields are the columns a widget reads from its rows: an entity
// list's columns, or a pivot's rows, cols and measures, a time series' date
// and value, an alert list's status and title. Those other widgets also get
// the fields their settings default to. Nil when the config names none.
func widgetRowFields(config map[string]any) []string {
	var fields []string
	add := func(name any) {
		if s, ok := name.(string); ok && safeFilterKey(s) && !slices.Contains(fields, s) {
			fields = append(fields, s)
		}
	}
	for _, key := range []string{"columns", "rows", "cols"} {
		list, _ := config[key].([]any)
		for _, name := range list {
			add(name)
		}
	}
	measures, _ := config["measures"].([]any)
	for _, m := range measures {
		if measure, ok := m.(map[string]any); ok {
			add(measure["field"])
		}
	}
	for _, key := range []string{"dateField", "valueField", "statusField", "titleField"} {
		add(config[key])
	}
	if _, entityList := config["columns"]; len(fields) > 0 && !entityList {
		for _, name := range []string{"id", "name", "status", "total", "created_at"} {
			add(name)
		}
	}
	return fields
}

func (s *DefaultConfigService) queryEntityAggregate(ctx context.Context, tenantID, companyID, entity string, config map[string]any) (types.QueryWidgetDataResponse, error) {
	cols := s.widgetColumns(ctx, entity)
	if err := cols.refuse(config); err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	filters, err := s.widgetFilters(ctx, companyID, entity, config, cols)
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	field, _ := config["field"].(string)
	if field == "" {
		field = "__count__"
	}
	if field != "__count__" {
		// Summing a field the caller may not read would disclose it.
		if _, readable := s.auth.StripReadRestrictedFields(ctx, entity, map[string]any{field: 0})[field]; !readable {
			return types.QueryWidgetDataResponse{}, apperr.Forbidden("field " + field + " is not readable")
		}
	}
	agg, _ := config["agg"].(string)
	if agg == "" {
		agg = "count"
	}
	port := s.crudPort
	var value float64
	if agg == "count" || field == "__count__" {
		total, err := port.Count(ctx, entity, filters)
		if err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		value = float64(total)
	} else {
		sum, err := port.Sum(ctx, entity, field, filters)
		if err != nil {
			return types.QueryWidgetDataResponse{}, err
		}
		if agg == "avg" {
			total, err := port.Count(ctx, entity, filters)
			if err != nil {
				return types.QueryWidgetDataResponse{}, err
			}
			if total > 0 {
				value = sum / float64(total)
			}
		} else {
			value = sum
		}
	}
	return types.QueryWidgetDataResponse{Data: map[string]any{"value": value}}, nil
}

func (s *DefaultConfigService) queryReportSnapshot(
	ctx context.Context,
	tenantID, companyID, period string,
) (types.QueryWidgetDataResponse, error) {
	dashReq := types.DashboardRequest{
		TenantID:  tenantID,
		CompanyID: companyID,
		Period:    period,
	}
	metrics, err := s.svc.GetKPIMetrics(ctx, dashReq)
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}
	data, err := s.svc.GetDashboardData(ctx, dashReq)
	if err != nil {
		return types.QueryWidgetDataResponse{}, err
	}

	customers := intFromAny(data.Metrics["total_customers"])
	snapshot := map[string]any{
		"revenue":        metrics.Revenue,
		"sales_count":    metrics.OrdersCount,
		"average_order":  metrics.AverageOrder,
		"growth":         metrics.Growth,
		"customers":      customers,
		"low_stock":      intFromAny(data.Metrics["low_stock_count"]),
		"pending_orders": intFromAny(data.Metrics["pending_orders"]),
	}
	return types.QueryWidgetDataResponse{Data: snapshot}, nil
}
