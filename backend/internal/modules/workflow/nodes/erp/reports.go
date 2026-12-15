package erp

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
)

// erp-generate-report builds its numbers from the ERP's own report functions
// (the ones behind the reports hub, the low-stock tile and the valuation
// report), run for the user the workflow acts for. It never totals a page of
// rows itself: a figure it cannot get from the ERP fails the node.

type GenerateReportNode struct{}

const (
	reportSalesSummary       = "sales_summary"
	reportTopProducts        = "top_products"
	reportCashierPerformance = "cashier_performance"
	reportLowStock           = "low_stock"
	reportInventoryValuation = "inventory_valuation"
	reportCustomerActivity   = "customer_activity"

	defaultReportRows = 10
	maxReportRows     = 200
)

// reportBuilders maps each report type to the function that computes it.
var reportBuilders = map[string]func(reportRequest) (*report, error){
	reportSalesSummary:       buildSalesSummary,
	reportTopProducts:        buildTopProducts,
	reportCashierPerformance: buildCashierPerformance,
	reportLowStock:           buildLowStock,
	reportInventoryValuation: buildInventoryValuation,
	reportCustomerActivity:   buildCustomerActivity,
}

// reportTypes lists the report types in the order the inspector offers them.
var reportTypes = []string{
	reportSalesSummary, reportTopProducts, reportCashierPerformance,
	reportLowStock, reportInventoryValuation, reportCustomerActivity,
}

var generateReportType = nodes.NodeType{
	ID: "erp-generate-report", Name: "Generate Report", Type: "erp-generate-report",
	Category:    nodes.CategoryERP,
	Description: "Build an ERP report from the ERP's own report figures, for the user the workflow acts for.", Icon: "file-text",
	Tags: []string{"ERP", "Reports"},
	Inputs: []nodes.Parameter{
		{Name: "reportType", Type: "string", Description: "One of: " + strings.Join(reportTypes, ", "), Required: true},
		{Name: "dateFrom", Type: "string", Description: "First day of the period, YYYY-MM-DD (sales and customer reports; default 30 days ending at dateTo)"},
		{Name: "dateTo", Type: "string", Description: "Last day of the period, YYYY-MM-DD (default today)"},
		{Name: "limit", Type: "number", Description: "Rows listed in the report (default 10, at most 200); totals always cover everything"},
		{Name: "format", Type: "string", Description: "html (default) also renders htmlBody; json returns data and summary only"},
		{Name: "language", Type: "string", Description: "Language of the report text: en (default) or ar"},
	},
	Outputs: []nodes.Parameter{
		{Name: "reportName", Type: "string", Description: "Report title"},
		{Name: "summary", Type: "string", Description: "Plain-text summary"},
		{Name: "htmlBody", Type: "string", Description: "HTML report body (empty when format is json)"},
		{Name: "data", Type: "json", Description: "Structured report: totals, period and rows"},
	},
	ConfigSchema: inputOptions(map[string][]string{
		"reportType": reportTypes,
		"format":     {"html", "json"},
		"language":   {"en", "ar"},
	}),
}

// reportRequest is one validated erp-generate-report call.
type reportRequest struct {
	ctx      context.Context
	erp      nodes.ERPFunctions
	crud     nodes.EntityCRUD
	dateFrom string
	dateTo   string
	limit    int
	// companyID is the run's company (runCompany).
	companyID string
	text      reportText
	location  *time.Location
	// decimals are the minor units of the company's currency: money in the
	// summary and the table is written with them.
	decimals int
}

// report is a computed report: its data, and the table the HTML shows.
type report struct {
	name    string
	summary string
	data    map[string]any
	columns []reportColumn
	rows    []map[string]any
}

// amount writes a money figure with the decimals of the company's currency.
func (r reportRequest) amount(v any) string {
	return strconv.FormatFloat(nodes.CoerceFloat64(v), 'f', r.decimals, 64)
}

type reportColumn struct {
	key   string
	label string
	kind  columnKind
}

type columnKind int

const (
	columnText columnKind = iota
	columnAmount
	columnQuantity
)

func (GenerateReportNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	req, build, format, err := parseReportRequest(nc)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	rep, err := build(req)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	htmlBody := ""
	if format == "html" {
		htmlBody = renderReportHTML(rep, req)
	}
	return nodes.NodeResult{Outputs: nodes.NormalizeOutputs(map[string]any{
		"reportName": rep.name,
		"summary":    rep.summary,
		"htmlBody":   htmlBody,
		"data":       rep.data,
	})}, nil
}

func parseReportRequest(nc nodes.NodeContext) (reportRequest, func(reportRequest) (*report, error), string, error) {
	var req reportRequest
	env, _ := nc.Env.(nodes.Env)
	if env.Functions == nil || env.CRUD == nil {
		return req, nil, "", fmt.Errorf("ERP reports are not configured")
	}
	reportType := strings.TrimSpace(nodes.CoerceString(nc.Inputs["reportType"]))
	build, known := reportBuilders[reportType]
	if !known {
		return req, nil, "", fmt.Errorf("unknown reportType %q; use one of: %s", reportType, strings.Join(reportTypes, ", "))
	}
	format := strings.ToLower(strings.TrimSpace(nodes.CoerceString(nc.Inputs["format"])))
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "json" {
		return req, nil, "", fmt.Errorf("format must be html or json, got %q", format)
	}
	language := strings.ToLower(strings.TrimSpace(nodes.CoerceString(nc.Inputs["language"])))
	if language == "" {
		language = "en"
	}
	text, ok := reportTexts[language]
	if !ok {
		return req, nil, "", fmt.Errorf("language must be en or ar, got %q", language)
	}
	limit, err := pageNumber(nc.Inputs["limit"], "limit", defaultReportRows, 1)
	if err != nil {
		return req, nil, "", err
	}
	location := time.UTC
	if env.Timezone != "" {
		if location, err = time.LoadLocation(env.Timezone); err != nil {
			return req, nil, "", fmt.Errorf("company timezone %q is not valid: %w", env.Timezone, err)
		}
	}
	req = reportRequest{
		ctx: nc.Ctx, erp: env.Functions, crud: env.CRUD,
		dateFrom:  strings.TrimSpace(nodes.CoerceString(nc.Inputs["dateFrom"])),
		dateTo:    strings.TrimSpace(nodes.CoerceString(nc.Inputs["dateTo"])),
		limit:     min(limit, maxReportRows),
		companyID: runCompany(nc),
		text:      text,
		location:  location,
		decimals:  money.Decimals(env.Currency),
	}
	if _, _, err := req.period(); err != nil {
		return req, nil, "", err
	}
	return req, build, format, nil
}

// salesAnalytics runs the reports hub query for the request's period: totals
// and sales by day, cashier and product, computed in the database.
func salesAnalytics(req reportRequest) (map[string]any, error) {
	result, err := req.erp.Call(req.ctx, fnSalesAnalytics, map[string]any{
		"date_from": req.dateFrom, "date_to": req.dateTo, "product_limit": req.limit,
	})
	if err != nil {
		return nil, err
	}
	analytics, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s returned %T, not a report", fnSalesAnalytics, result)
	}
	return analytics, nil
}

func periodOf(analytics map[string]any) map[string]any {
	return map[string]any{
		"from": analytics["date_from"], "to": analytics["date_to"], "timezone": analytics["timezone"],
	}
}

func buildSalesSummary(req reportRequest) (*report, error) {
	analytics, err := salesAnalytics(req)
	if err != nil {
		return nil, err
	}
	t := req.text
	daily := objects(analytics["daily"])
	return &report{
		name: t.label(reportSalesSummary),
		summary: fmt.Sprintf(t.salesSummary, analytics["date_from"], analytics["date_to"],
			quantity(analytics["transactions"]), req.amount(analytics["net"]), req.amount(analytics["sales"]), req.amount(analytics["returns"])),
		data: map[string]any{
			"reportType": reportSalesSummary, "period": periodOf(analytics),
			"sales": analytics["sales"], "returns": analytics["returns"], "net": analytics["net"],
			"transactions": analytics["transactions"], "averageSale": analytics["average_sale"],
			"daily": daily, "byTender": objects(analytics["by_tender"]),
		},
		columns: []reportColumn{
			{"date", t.label("date"), columnText}, {"transactions", t.label("transactions"), columnQuantity},
			{"sales", t.label("sales"), columnAmount}, {"returns", t.label("returns"), columnAmount}, {"net", t.label("net"), columnAmount},
		},
		rows: daily,
	}, nil
}

func buildTopProducts(req reportRequest) (*report, error) {
	analytics, err := salesAnalytics(req)
	if err != nil {
		return nil, err
	}
	t := req.text
	products := objects(analytics["by_product"])
	return &report{
		name:    t.label(reportTopProducts),
		summary: fmt.Sprintf(t.topProducts, len(products), analytics["date_from"], analytics["date_to"]),
		data: map[string]any{
			"reportType": reportTopProducts, "period": periodOf(analytics), "count": float64(len(products)), "products": products,
		},
		columns: []reportColumn{
			{"name", t.label("product"), columnText}, {"sku", t.label("sku"), columnText}, {"category", t.label("category"), columnText},
			{"quantity", t.label("quantity"), columnQuantity}, {"revenue", t.label("revenue"), columnAmount},
		},
		rows: products,
	}, nil
}

func buildCashierPerformance(req reportRequest) (*report, error) {
	analytics, err := salesAnalytics(req)
	if err != nil {
		return nil, err
	}
	t := req.text
	cashiers := objects(analytics["by_cashier"])
	return &report{
		name: t.label(reportCashierPerformance),
		summary: fmt.Sprintf(t.cashierPerformance, quantity(analytics["transactions"]), len(cashiers),
			analytics["date_from"], analytics["date_to"], req.amount(analytics["net"])),
		data: map[string]any{
			"reportType": reportCashierPerformance, "period": periodOf(analytics),
			"transactions": analytics["transactions"], "net": analytics["net"], "cashiers": cashiers,
		},
		columns: []reportColumn{
			{"cashier_name", t.label("cashier"), columnText}, {"transactions", t.label("transactions"), columnQuantity},
			{"sales", t.label("sales"), columnAmount}, {"returns", t.label("returns"), columnAmount}, {"net", t.label("net"), columnAmount},
		},
		rows: cashiers,
	}, nil
}

func buildLowStock(req reportRequest) (*report, error) {
	result, err := req.erp.Call(req.ctx, fnLowStockItems, map[string]any{"limit": req.limit})
	if err != nil {
		return nil, err
	}
	lowStock, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s returned %T, not a report", fnLowStockItems, result)
	}
	t := req.text
	items := objects(lowStock["items"])
	return &report{
		name:    t.label(reportLowStock),
		summary: fmt.Sprintf(t.lowStock, quantity(lowStock["count"]), len(items)),
		data:    map[string]any{"reportType": reportLowStock, "count": lowStock["count"], "items": items},
		columns: []reportColumn{
			{"name", t.label("product"), columnText}, {"variant_name", t.label("variant"), columnText}, {"sku", t.label("sku"), columnText},
			{"on_hand", t.label("onHand"), columnQuantity}, {"threshold", t.label("threshold"), columnQuantity},
		},
		rows: items,
	}, nil
}

func buildInventoryValuation(req reportRequest) (*report, error) {
	if req.companyID == "" {
		return nil, errValuationNeedsCompany
	}
	result, err := req.erp.Call(req.ctx, fnInventoryValuation, map[string]any{"company_id": req.companyID})
	if err != nil {
		return nil, err
	}
	valuation, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s returned %T, not a report", fnInventoryValuation, result)
	}
	if incomplete, _ := valuation["incomplete"].(bool); incomplete {
		return nil, fmt.Errorf("the ERP could not value the whole inventory; no partial total is reported")
	}
	t := req.text
	all := objects(valuation["rows"])
	slices.SortStableFunc(all, func(a, b map[string]any) int {
		return cmp.Compare(nodes.CoerceFloat64(b["total_value"]), nodes.CoerceFloat64(a["total_value"]))
	})
	listed := all[:min(len(all), req.limit)]
	return &report{
		name:    t.label(reportInventoryValuation),
		summary: fmt.Sprintf(t.inventoryValuation, req.amount(valuation["total_value"]), len(all)),
		data: map[string]any{
			"reportType": reportInventoryValuation, "totalValue": valuation["total_value"],
			"valuationMethod": valuation["valuation_method"], "productCount": float64(len(all)),
			"unknownCostRows":   nodes.CoerceFloat64(valuation["unknown_cost_rows"]),
			"negativeStockRows": nodes.CoerceFloat64(valuation["negative_stock_rows"]), "rows": listed,
		},
		columns: []reportColumn{
			{"product_name", t.label("product"), columnText}, {"quantity", t.label("quantity"), columnQuantity},
			{"unit_cost", t.label("unitCost"), columnAmount}, {"total_value", t.label("value"), columnAmount},
		},
		rows: listed,
	}, nil
}

// buildCustomerActivity counts customers through the entity policy: everyone
// on file and those added in the period. The ERP has no customer report
// function, and a count is the one figure the entity API gives exactly.
func buildCustomerActivity(req reportRequest) (*report, error) {
	from, to, err := req.period()
	if err != nil {
		return nil, err
	}
	_, onFile, err := req.crud.List(req.ctx, "Customer", nil, 1, 0)
	if err != nil {
		return nil, err
	}
	added, addedTotal, err := req.crud.List(req.ctx, "Customer", map[string]any{
		"created_at": map[string]any{"$gte": from.Format(time.RFC3339), "$lt": to.AddDate(0, 0, 1).Format(time.RFC3339)},
	}, req.limit, 0)
	if err != nil {
		return nil, err
	}
	t := req.text
	fromDay, toDay := from.Format(time.DateOnly), to.Format(time.DateOnly)
	return &report{
		name:    t.label(reportCustomerActivity),
		summary: fmt.Sprintf(t.customerActivity, fromDay, toDay, addedTotal, onFile),
		data: map[string]any{
			"reportType":   reportCustomerActivity,
			"period":       map[string]any{"from": fromDay, "to": toDay, "timezone": req.location.String()},
			"newCustomers": float64(addedTotal), "customersOnFile": float64(onFile), "customers": added,
		},
		columns: []reportColumn{
			{"full_name", t.label("customer"), columnText}, {"email", t.label("email"), columnText},
			{"phone", t.label("phone"), columnText}, {"created_at", t.label("added"), columnText},
		},
		rows: added,
	}, nil
}

// period is the request's first and last day at midnight in the company
// timezone: the 30 days ending today unless the inputs say otherwise.
func (r reportRequest) period() (from, to time.Time, err error) {
	now := time.Now().In(r.location)
	to = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, r.location)
	if r.dateTo != "" {
		if to, err = time.ParseInLocation(time.DateOnly, r.dateTo, r.location); err != nil {
			return from, to, fmt.Errorf("dateTo must be a date as YYYY-MM-DD, got %q", r.dateTo)
		}
	}
	from = to.AddDate(0, 0, -29)
	if r.dateFrom != "" {
		if from, err = time.ParseInLocation(time.DateOnly, r.dateFrom, r.location); err != nil {
			return from, to, fmt.Errorf("dateFrom must be a date as YYYY-MM-DD, got %q", r.dateFrom)
		}
	}
	if from.After(to) {
		return from, to, fmt.Errorf("dateFrom must not be after dateTo")
	}
	return from, to, nil
}

// objects reads a list of JSON objects out of a function result.
func objects(v any) []map[string]any {
	list, _ := v.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if object, ok := item.(map[string]any); ok {
			out = append(out, object)
		}
	}
	return out
}

// quantity writes a count or stock quantity without trailing zeros.
func quantity(v any) string {
	return nodes.FormatNumber(nodes.CoerceFloat64(v))
}

func (c reportColumn) cell(row map[string]any, req reportRequest) string {
	switch c.kind {
	case columnAmount:
		return req.amount(row[c.key])
	case columnQuantity:
		return quantity(row[c.key])
	default:
		return nodes.CoerceString(row[c.key])
	}
}

func renderReportHTML(rep *report, req reportRequest) string {
	text := req.text
	const (
		cellStyle   = "padding:6px 8px;border-bottom:1px solid " + platformemail.ColorBorder + ";color:" + platformemail.ColorText + ";font-size:13px;line-height:1.5"
		headStyle   = "padding:6px 8px;border-bottom:1px solid " + platformemail.ColorBorder + ";color:" + platformemail.ColorMuted + ";font-size:12px;font-weight:600"
		numberAlign = ";text-align:end;font-variant-numeric:tabular-nums"
		textAlign   = ";text-align:start"
	)
	var b strings.Builder
	fmt.Fprintf(&b, `<div dir="%s" lang="%s">`, text.dir, text.lang)
	b.WriteString(`<h1 style="margin:0 0 12px;color:` + platformemail.ColorText + `;font-size:20px;font-weight:600;line-height:1.3">` + html.EscapeString(rep.name) + `</h1>`)
	b.WriteString(`<p style="margin:0 0 16px;color:` + platformemail.ColorMuted + `;font-size:14px;line-height:1.6">` + html.EscapeString(rep.summary) + `</p>`)
	if len(rep.rows) > 0 {
		b.WriteString(`<table width="100%" cellpadding="0" cellspacing="0" border="0" style="border-collapse:collapse;background-color:` + platformemail.ColorSurfaceAlt + `;border:1px solid ` + platformemail.ColorBorder + `"><thead><tr>`)
		for _, column := range rep.columns {
			b.WriteString(`<th scope="col" style="` + headStyle + alignOf(column, textAlign, numberAlign) + `">` + html.EscapeString(column.label) + `</th>`)
		}
		b.WriteString(`</tr></thead><tbody>`)
		for _, row := range rep.rows {
			b.WriteString(`<tr>`)
			for _, column := range rep.columns {
				b.WriteString(`<td style="` + cellStyle + alignOf(column, textAlign, numberAlign) + `">` + html.EscapeString(column.cell(row, req)) + `</td>`)
			}
			b.WriteString(`</tr>`)
		}
		b.WriteString(`</tbody></table>`)
	}
	b.WriteString(`</div>`)
	return platformemail.WrapHTML(b.String())
}

func alignOf(column reportColumn, text, number string) string {
	if column.kind == columnText {
		return text
	}
	return number
}
