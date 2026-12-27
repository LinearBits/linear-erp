package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
)

// saleRevenueWindow reports a widget that is exactly the dashboard revenue
// (the sum, average or number of sales by total and sale date, no extra
// filters): the window it covers, in the caller's own sales for an "own
// records" role, and its aggregation. Every such widget reads the shared
// figures, net of returns, so they agree. Anything else, or a scope SQL cannot
// express, goes through the scoped entity rows.
func (s *DefaultConfigService) saleRevenueWindow(ctx context.Context, tenantID, companyID, entity, widgetType string, config map[string]any) (repository.SalesWindow, string, bool) {
	none := repository.SalesWindow{}
	if entity != "Sale" || companyID == "" {
		return none, "", false
	}
	agg, _ := config["agg"].(string)
	if agg == "" {
		agg = "count"
		if widgetType == "chart-timeseries" {
			agg = "sum"
		}
	}
	if widgetType != "kpi-grid" {
		switch agg {
		case "count":
		case "sum", "avg":
			if widgetValueField(config) != "total" {
				return none, "", false
			}
		default:
			return none, "", false
		}
	}
	for _, key := range []string{"dateField", "date_field"} {
		if field, _ := config[key].(string); field != "" && field != "created_at" && field != "sale_date" {
			return none, "", false
		}
	}
	if extra, _ := config["filters"].(map[string]any); len(extra) > 0 {
		return none, "", false
	}
	scope, ok := sqlRowScope(saleRowScope(ctx, s.auth, companyID))
	if !ok {
		return none, "", false
	}
	tz := companyTimezone(ctx, s.crudPort, companyID)
	loc := validitywindow.Location(tz)
	window := repository.SalesWindow{TenantID: tenantID, CompanyID: companyID, End: time.Now().In(loc), TZ: tz, Scope: scope}
	if period, _ := config["period"].(string); period != "" {
		window.Start, window.End, _, _ = getPeriodRange(period, loc)
	} else if widgetType == "chart-timeseries" {
		days := 30
		if l, ok := config["limit"].(float64); ok && l > 0 {
			days = min(int(l), 366)
		}
		// The last `days` company calendar days, today included: a rolling
		// UTC window began mid-day and drew days+1 bars.
		end := window.End
		window.Start = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1-days)
	}
	return window, agg, true
}

// revenueFigure is what a widget shows of net revenue over some sales.
func revenueFigure(agg string, net float64, sales int64) float64 {
	switch {
	case agg == "count":
		return float64(sales)
	case agg == "avg" && sales > 0:
		return net / float64(sales)
	case agg == "avg":
		return 0
	}
	return net
}

// revenueSaleStatuses are the sales every revenue figure counts.
var revenueSaleStatuses = []any{"completed", "partially_refunded", "refunded"}

// countOnlyStandingDocuments leaves voided and cancelled documents that carry
// money out of what a widget adds up, and sales that are not finished: they
// keep their totals. A widget that filters on status decides for itself.
func countOnlyStandingDocuments(entity string, filters map[string]any, cols widgetColumns) {
	if _, chosen := filters["status"]; chosen {
		return
	}
	if strings.EqualFold(entity, "Sale") {
		filters["status"] = map[string]any{"$in": revenueSaleStatuses}
		return
	}
	_, status := cols.types["status"]
	if status && (cols.types["total"].Number() || cols.types["amount"].Number()) {
		filters["status"] = map[string]any{"$ine": []string{"voided", "void", "cancelled", "canceled"}}
	}
}
