package erp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// stubFunctions answers ERP function calls from canned results and records
// each call's payload.
type stubFunctions struct {
	results map[string]any
	err     error
	calls   map[string]map[string]any
}

func (s *stubFunctions) Call(_ context.Context, function string, payload map[string]any) (any, error) {
	if s.calls == nil {
		s.calls = map[string]map[string]any{}
	}
	s.calls[function] = payload
	if s.err != nil {
		return nil, s.err
	}
	result, ok := s.results[function]
	if !ok {
		return nil, errors.New("unexpected ERP function " + function)
	}
	return result, nil
}

func salesAnalyticsFixture() map[string]any {
	return map[string]any{
		"date_from": "2026-09-01", "date_to": "2026-09-30", "timezone": "Africa/Cairo",
		"sales": 12500.5, "returns": 500.5, "net": 12000.0, "transactions": 1840.0, "average_sale": 6.79,
		"daily": []any{
			map[string]any{"date": "2026-09-01", "sales": 400.0, "returns": 0.0, "net": 400.0, "transactions": 61.0},
			map[string]any{"date": "2026-09-02", "sales": 350.25, "returns": 20.0, "net": 330.25, "transactions": 48.0},
		},
		"by_tender": []any{map[string]any{"method": "cash", "taken": 9000.0, "refunded": 300.0, "net": 8700.0}},
		"by_cashier": []any{
			map[string]any{"cashier_id": "u1", "cashier_name": "Mona", "sales": 7000.0, "returns": 100.0, "net": 6900.0, "transactions": 900.0},
			map[string]any{"cashier_id": "u2", "cashier_name": "Omar", "sales": 5500.5, "returns": 400.5, "net": 5100.0, "transactions": 940.0},
		},
		"by_product": []any{
			map[string]any{"product_id": "p1", "name": "Olive <oil>", "sku": "OL-1", "category": "Pantry", "quantity": 320.0, "revenue": 4800.0},
			map[string]any{"product_id": "p2", "name": "Rice", "sku": "RC-5", "category": "Pantry", "quantity": 500.5, "revenue": 3000.75},
		},
	}
}

func runReport(t *testing.T, env nodes.Env, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	return runReportIn(t, tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), env, inputs)
}

func runReportIn(t *testing.T, ctx context.Context, env nodes.Env, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := GenerateReportNode{}.Execute(nodes.NodeContext{Ctx: ctx, Env: env, Inputs: inputs})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

func TestGenerateReportSalesFiguresComeFromTheERP(t *testing.T) {
	fn := &stubFunctions{results: map[string]any{"getSalesAnalytics": salesAnalyticsFixture()}}
	env := nodes.Env{CRUD: &stubCRUD{}, Functions: fn}

	res := runReport(t, env, map[string]any{
		"reportType": "sales_summary", "dateFrom": "2026-09-01", "dateTo": "2026-09-30",
	})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	call := fn.calls["getSalesAnalytics"]
	if call["date_from"] != "2026-09-01" || call["date_to"] != "2026-09-30" {
		t.Fatalf("the period must reach the ERP query, got %#v", call)
	}
	data := res.Outputs["data"].(map[string]any)
	if data["net"] != 12000.0 || data["sales"] != 12500.5 || data["returns"] != 500.5 || data["transactions"] != 1840.0 {
		t.Fatalf("totals must be the ERP's own, got %#v", data)
	}
	if period := data["period"].(map[string]any); period["from"] != "2026-09-01" || period["timezone"] != "Africa/Cairo" {
		t.Fatalf("period = %#v", period)
	}
	summary := res.Outputs["summary"].(string)
	if !containsAll(summary, "2026-09-01", "2026-09-30", "1840 transactions", "net 12000.00", "sales 12500.50", "returns 500.50") {
		t.Fatalf("summary = %q", summary)
	}
	body := res.Outputs["htmlBody"].(string)
	if !containsAll(body, `dir="ltr"`, "<table", "Sales Summary", "<th", "Transactions", "330.25") {
		t.Fatalf("the HTML must be a table of the daily rows, got %s", body)
	}
	if strings.Contains(body, "<pre") {
		t.Fatal("the HTML must not dump raw JSON")
	}

	top := runReport(t, env, map[string]any{"reportType": "top_products", "limit": 25.0})
	if top.Error != "" {
		t.Fatalf("top products: %s", top.Error)
	}
	if fn.calls["getSalesAnalytics"]["product_limit"] != 25 {
		t.Fatalf("limit must bound the product ranking in the ERP, got %#v", fn.calls["getSalesAnalytics"])
	}
	products := top.Outputs["data"].(map[string]any)["products"].([]any)
	if first := products[0].(map[string]any); len(products) != 2 || first["name"] != "Olive <oil>" || first["revenue"] != 4800.0 {
		t.Fatalf("products must keep the ERP's ranking, got %#v", products)
	}
	if problem := nodes.JSONShapeProblem(top.Outputs); problem != "" {
		t.Fatalf("report outputs must be plain JSON for downstream nodes: %s", problem)
	}
	if !containsAll(top.Outputs["htmlBody"].(string), "Olive &lt;oil&gt;", "4800.00", "500.5") {
		t.Fatalf("product table must be escaped and formatted: %s", top.Outputs["htmlBody"])
	}

	cashiers := runReport(t, env, map[string]any{"reportType": "cashier_performance"})
	if cashiers.Error != "" || !containsAll(cashiers.Outputs["summary"].(string), "1840 transactions", "2 cashiers") {
		t.Fatalf("cashier performance: %q %q", cashiers.Error, cashiers.Outputs["summary"])
	}
}

func TestGenerateReportStockAndValuation(t *testing.T) {
	fn := &stubFunctions{results: map[string]any{
		"getLowStockItems": map[string]any{"count": 37.0, "items": []any{
			map[string]any{"product_id": "p1", "name": "Rice", "sku": "RC-5", "on_hand": 2.0, "threshold": 10.0},
		}},
		"getInventoryValuation": map[string]any{
			"total_value": 98765.43, "valuation_method": "weighted_average", "unknown_cost_rows": 1.0,
			"rows": []any{
				map[string]any{"product_id": "p1", "product_name": "Rice", "quantity": 10.0, "unit_cost": 5.0, "total_value": 50.0},
				map[string]any{"product_id": "p2", "product_name": "Oil", "quantity": 4.0, "unit_cost": 100.0, "total_value": 400.0},
				map[string]any{"product_id": "p3", "product_name": "Salt", "quantity": 1.0, "unit_cost": 1.0, "total_value": 1.0},
			},
		},
	}}
	env := nodes.Env{CRUD: &stubCRUD{}, Functions: fn}

	low := runReport(t, env, map[string]any{"reportType": "low_stock", "format": "json"})
	if low.Error != "" {
		t.Fatalf("low stock: %s", low.Error)
	}
	if data := low.Outputs["data"].(map[string]any); data["count"] != 37.0 || len(data["items"].([]any)) != 1 {
		t.Fatalf("the low-stock count is the ERP's full count, not the listed rows: %#v", data)
	}
	if low.Outputs["htmlBody"] != "" {
		t.Fatalf("format json must not render HTML, got %q", low.Outputs["htmlBody"])
	}

	valuation := runReport(t, env, map[string]any{"reportType": "inventory_valuation", "limit": 2.0})
	if valuation.Error != "" {
		t.Fatalf("valuation: %s", valuation.Error)
	}
	if got := fn.calls["getInventoryValuation"]; got["company_id"] != "c1" {
		t.Fatalf("the valuation must be asked for the run's company, got payload %#v", got)
	}
	data := valuation.Outputs["data"].(map[string]any)
	rows := data["rows"].([]any)
	if data["totalValue"] != 98765.43 || data["productCount"] != 3.0 || len(rows) != 2 || rows[0].(map[string]any)["product_name"] != "Oil" {
		t.Fatalf("the total covers everything while the listed rows are the %d most valuable, got %#v", 2, data)
	}

	fn.results["getInventoryValuation"] = map[string]any{"total_value": 10.0, "incomplete": true, "rows": []any{}}
	if res := runReport(t, env, map[string]any{"reportType": "inventory_valuation"}); !strings.Contains(res.Error, "no partial total") {
		t.Fatalf("an incomplete valuation must fail instead of reporting a partial total, got %q %#v", res.Error, res.Outputs)
	}
}

func TestGenerateReportCustomerActivityCountsThroughTheEntityPolicy(t *testing.T) {
	stub := &stubCRUD{}
	var periodFilter map[string]any
	stub.listFn = func(_ context.Context, entityType string, filters map[string]any, _, _ int) ([]map[string]any, int, error) {
		if entityType != "Customer" {
			t.Fatalf("unexpected entity %q", entityType)
		}
		if len(filters) == 0 {
			return nil, 340, nil
		}
		periodFilter, _ = filters["created_at"].(map[string]any)
		return []map[string]any{{"full_name": "Layla", "created_at": "2026-09-03T10:00:00Z"}}, 12, nil
	}
	res := runReport(t, nodes.Env{CRUD: stub, Functions: &stubFunctions{}, Timezone: "Africa/Cairo"}, map[string]any{
		"reportType": "customer_activity", "dateFrom": "2026-09-01", "dateTo": "2026-09-30", "language": "ar",
	})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if periodFilter["$gte"] != "2026-09-01T00:00:00+03:00" || periodFilter["$lt"] != "2026-10-01T00:00:00+03:00" {
		t.Fatalf("the period must be whole days in the company timezone, got %#v", periodFilter)
	}
	data := res.Outputs["data"].(map[string]any)
	if data["newCustomers"] != 12.0 || data["customersOnFile"] != 340.0 {
		t.Fatalf("counts must be the entity totals, got %#v", data)
	}
	if !containsAll(res.Outputs["htmlBody"].(string), `dir="rtl"`, `lang="ar"`, "نشاط العملاء", "Layla") {
		t.Fatalf("an Arabic report must be right-to-left with Arabic labels: %s", res.Outputs["htmlBody"])
	}
}

func TestGenerateReportFailsInsteadOfGuessing(t *testing.T) {
	fn := &stubFunctions{results: map[string]any{"getSalesAnalytics": salesAnalyticsFixture()}}
	env := nodes.Env{CRUD: &stubCRUD{}, Functions: fn}
	cases := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"unknown report type", map[string]any{"reportType": "profit_forecast"}, "unknown reportType"},
		{"missing report type", map[string]any{}, "unknown reportType"},
		{"bad format", map[string]any{"reportType": "sales_summary", "format": "pdf"}, "format must be html or json"},
		{"bad language", map[string]any{"reportType": "sales_summary", "language": "fr"}, "language must be en or ar"},
		{"bad date", map[string]any{"reportType": "sales_summary", "dateFrom": "01/09/2026"}, "dateFrom must be a date"},
		{"inverted period", map[string]any{"reportType": "sales_summary", "dateFrom": "2026-10-01", "dateTo": "2026-09-01"}, "must not be after"},
		{"bad limit", map[string]any{"reportType": "sales_summary", "limit": -1.0}, "limit must be a whole number"},
	}
	for _, tc := range cases {
		if res := runReport(t, env, tc.inputs); !strings.Contains(res.Error, tc.want) || len(res.Outputs) != 0 {
			t.Fatalf("%s: want error containing %q and no outputs, got %q %#v", tc.name, tc.want, res.Error, res.Outputs)
		}
	}

	// A permission error from the ERP is the node's error; nothing else is tried.
	denied := &stubFunctions{err: errors.New("workflow owner: not allowed to run getSalesAnalytics (needs dashboard:view)")}
	res := runReport(t, nodes.Env{CRUD: &stubCRUD{}, Functions: denied}, map[string]any{"reportType": "sales_summary"})
	if !strings.Contains(res.Error, "not allowed to run getSalesAnalytics") || len(denied.calls) != 1 {
		t.Fatalf("a denied report must fail with the ERP's reason, got %q after calls %v", res.Error, denied.calls)
	}

	if res := runReport(t, nodes.Env{CRUD: &stubCRUD{}}, map[string]any{"reportType": "sales_summary"}); !strings.Contains(res.Error, "not configured") {
		t.Fatalf("without the ERP functions port the node must say so, got %q", res.Error)
	}
}

// Money was written with two decimals whatever the company's currency: a
// Kuwaiti company's 400.125 KWD read 400.13 in the summary and the table
// (the data output kept the exact figure).
func TestGenerateReportWritesMoneyInTheCompanyCurrency(t *testing.T) {
	analytics := salesAnalyticsFixture()
	analytics["net"], analytics["sales"], analytics["returns"] = 12000.125, 12500.625, 500.5
	analytics["daily"] = []any{
		map[string]any{"date": "2026-09-01", "sales": 400.125, "returns": 0.0, "net": 400.125, "transactions": 61.0},
	}
	fn := &stubFunctions{results: map[string]any{"getSalesAnalytics": analytics}}
	inputs := map[string]any{"reportType": "sales_summary", "dateFrom": "2026-09-01", "dateTo": "2026-09-30"}

	kwd := runReport(t, nodes.Env{CRUD: &stubCRUD{}, Functions: fn, Currency: "KWD"}, inputs)
	if kwd.Error != "" {
		t.Fatalf("unexpected error: %s", kwd.Error)
	}
	if summary := kwd.Outputs["summary"].(string); !containsAll(summary, "net 12000.125", "sales 12500.625", "returns 500.500") {
		t.Fatalf("KWD summary = %q, want three decimals", summary)
	}
	if body := kwd.Outputs["htmlBody"].(string); !strings.Contains(body, "400.125") {
		t.Fatalf("KWD table must keep the third decimal: %s", body)
	}

	// No currency on file: two decimals, as before.
	plain := runReport(t, nodes.Env{CRUD: &stubCRUD{}, Functions: fn}, inputs)
	if summary := plain.Outputs["summary"].(string); !strings.Contains(summary, "returns 500.50") || strings.Contains(summary, "500.500") {
		t.Fatalf("summary without a currency = %q, want two decimals", summary)
	}
}

// The ERP values stock one company at a time and refuses a valuation without
// one. A run started by an event carries the event's company; a run with no
// company at all fails the step before asking.
func TestGenerateReportValuesTheRunsCompany(t *testing.T) {
	valuation := map[string]any{"total_value": 5.0, "rows": []any{}}
	fn := &stubFunctions{results: map[string]any{"getInventoryValuation": valuation}}
	tenantOnly := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})

	env := nodes.Env{CRUD: &stubCRUD{}, Functions: fn, ERPTrigger: &nodes.ERPTriggerData{TenantID: "t1", CompanyID: "c-event"}}
	if res := runReportIn(t, tenantOnly, env, map[string]any{"reportType": "inventory_valuation"}); res.Error != "" {
		t.Fatalf("event run valuation: %s", res.Error)
	}
	if got := fn.calls["getInventoryValuation"]["company_id"]; got != "c-event" {
		t.Fatalf("an event run values the event's company, got %v", got)
	}

	fn.calls = nil
	res := runReportIn(t, tenantOnly, nodes.Env{CRUD: &stubCRUD{}, Functions: fn}, map[string]any{"reportType": "inventory_valuation"})
	if res.Error != errValuationNeedsCompany.Error() || fn.calls != nil {
		t.Fatalf("a run without a company must fail before calling the ERP, got %q (calls %#v)", res.Error, fn.calls)
	}
}
