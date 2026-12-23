package reportdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func on(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func december(currency string) Options {
	return Options{
		From: on("2026-12-01"), To: on("2026-12-31"), At: time.Date(2027, 1, 1, 7, 0, 0, 0, time.UTC),
		Currency: currency, AgingLimits: []int{30, 60, 90},
	}
}

// written returns the mail's text and the CSV files joined, without the BOM.
func written(t *testing.T, report string, result any, o Options) (html, text, csv string) {
	t.Helper()
	d, err := Build(report, result, o)
	if err != nil {
		t.Fatal(err)
	}
	html, text, err = d.Mail("Nile Repairs").Render()
	if err != nil {
		t.Fatal(err)
	}
	files, err := d.Files("Nile " + d.Title)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasPrefix(string(f.Content), utf8BOM) {
			t.Errorf("%s has no byte order mark", f.Filename)
		}
		csv += f.Filename + "\n" + strings.ReplaceAll(strings.TrimPrefix(string(f.Content), utf8BOM), "\r\n", "\n")
	}
	return html, text, csv
}

func mustContain(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("%s is missing %q:\n%s", what, want, got)
		}
	}
}

func TestStatementIsWrittenAsItsLines(t *testing.T) {
	html, text, csv := written(t, ProfitLoss, map[string]any{
		"revenue":       map[string]any{"sales": 1234567.5, "other_income": 0},
		"expenses":      map[string]any{"rent": 2000.0},
		"total_revenue": 1234567.5, "total_cogs": 1300000.0, "gross_profit": -65432.5, "total_expenses": 2000.0, "net_profit": -67432.5,
	}, december("EGP"))
	mustContain(t, "text", text, "Profit and loss", "1 Dec 2026 to 31 Dec 2026. Amounts are in EGP.", "Sales | 1,234,567.50", "Net profit | -67,432.50", "Rent | 2,000.00")
	mustContain(t, "csv", csv, "nile-profit-and-loss.csv\nLine,Amount\nRevenue,\nSales,1234567.50\n", "Net profit,-67432.50")
	if strings.Contains(text, "Other income") || strings.Contains(html, "{") {
		t.Errorf("an empty line or raw data is shown:\n%s", text)
	}
}

func TestAmountsFollowTheCurrency(t *testing.T) {
	for currency, want := range map[string]string{"KWD": "1,234.500", "JPY": "1,235", "USD": "1,234.50"} {
		_, text, _ := written(t, CashFlow, map[string]any{"closing_cash": 1234.5}, december(currency))
		mustContain(t, currency, text, "Cash at the end | "+want)
	}
}

func TestAgingSplitsTheDebtPerParty(t *testing.T) {
	report := map[string]any{
		"buckets":      map[string]any{"current": 50.0, "1-30": 100.0, "31-60": -20.0, "61-90": 0.0, "90+": 300.0},
		"bucket_order": []string{"current", "1-30", "31-60", "61-90", "90+"}, "total_outstanding": 430.0,
	}
	items := []map[string]any{
		{"kind": "invoice", "party_id": "c1", "party_name": "Mona", "date": "2026-11-01", "due_date": "2026-12-20", "amount": 100.0},
		{"kind": "invoice", "party_id": "c1", "party_name": "Mona", "date": "2026-12-30", "due_date": "2027-01-30", "amount": 50.0},
		// A credit ages from its own day, whatever day it is due.
		{"kind": "invoice", "party_id": "c1", "party_name": "Mona", "date": "2026-11-20", "due_date": "2027-06-01", "amount": -20.0},
		{"kind": "invoice", "party_id": "c2", "party_name": "=cmd()", "date": "2026-08-01", "due_date": "2026-08-31", "amount": 300.0},
	}
	_, text, csv := written(t, ReceivablesAging, AgingData{Report: report, OpenItems: map[string]any{"items": items}}, december("EGP"))
	mustContain(t, "text", text, "Up to 31 Dec 2026", "Total owed: 430.00", "Not yet due: 50.00",
		"Mona | 50.00 | 100.00 | -20.00 | 0.00 | 0.00 | 130.00", "Total | 50.00 | 100.00 | -20.00 | 0.00 | 300.00 | 430.00")
	mustContain(t, "csv", csv, "'=cmd(),0.00,0.00,0.00,0.00,300.00,300.00")
	if strings.Index(text, "=cmd()") > strings.Index(text, "Mona |") {
		t.Error("the largest debt is not first")
	}

	// Without the open items the totals still arrive.
	_, text, _ = written(t, PayablesAging, AgingData{Report: report}, december("EGP"))
	mustContain(t, "totals only", text, "Not yet due | 1-30 days late", "50.00 | 100.00 | -20.00")
}

func TestLongReportGoesInTheFile(t *testing.T) {
	rows := make([]map[string]any, 0, fileRows+1)
	for i := range fileRows + 1 {
		rows = append(rows, map[string]any{"product_name": fmt.Sprintf("P%05d", i), "quantity": 1.25, "unit_cost": 2.0, "total_value": float64(fileRows + 1 - i)})
	}
	_, text, csv := written(t, InventoryValuation, map[string]any{"rows": rows, "total_value": 99.0, "unknown_cost_rows": 1}, december("EGP"))
	mustContain(t, "text", text, "At 1 Jan 2027, 07:00", "P00049", "The first 50 of 5001 rows", "The attached file has the first 5000 of 5001 rows", "1 row has no cost", "Total |  |  |  | 99.00")
	mustContain(t, "csv", csv, "P04999,,1.25,2.00,2.00")
	if strings.Contains(text, "P00050") || strings.Contains(csv, "P05000") || strings.Contains(csv, "Total") {
		t.Error("more rows than promised, or a total under part of the rows")
	}
}

func TestSalesReport(t *testing.T) {
	html, text, csv := written(t, Sales, map[string]any{
		"sales": 900.0, "returns": 100.0, "net": 800.0, "transactions": 12, "average_sale": 75.0,
		"daily": []map[string]any{
			{"date": "2026-12-01", "sales": 500.0, "returns": 0.0, "net": 500.0, "transactions": 7},
			{"date": "2026-12-02", "sales": 400.0, "returns": 100.0, "net": 300.0, "transactions": 5},
		},
		"by_tender":  []map[string]any{{"method": "bank_transfer", "taken": 900.0, "refunded": 100.0, "net": 800.0}},
		"by_product": []map[string]any{{"name": "<b>Tea</b>", "sku": "T1", "quantity": 3, "revenue": 30.0}},
	}, december("EGP"))
	mustContain(t, "text", text, "Net sales: 800.00", "Number of sales: 12", "Tue 1 Dec 2026 | 7 | 500.00 | 0.00 | 500.00",
		"Total | 12 | 900.00 | 100.00 | 800.00", "By payment method", "Bank transfer | 900.00")
	mustContain(t, "html", html, "&lt;b&gt;Tea&lt;/b&gt;")
	mustContain(t, "csv", csv, "nile-sales-report-by-day.csv", "nile-sales-report-by-payment-method.csv", "nile-sales-report-best-sellers.csv")
}

func TestEmptyReportSaysSo(t *testing.T) {
	for report, want := range map[string]string{
		Sales: "Nothing was sold.", LowStock: "Nothing is low.", Transactions: "Nothing was posted.",
		TrialBalance: "Nothing was posted.", InventoryValuation: "There is no stock on hand.",
	} {
		_, text, csv := written(t, report, map[string]any{"is_balanced": true}, december("EGP"))
		mustContain(t, report, text, want)
		if csv != "" {
			t.Errorf("%s has a file with nothing in it: %s", report, csv)
		}
	}
	_, text, _ := written(t, ReceivablesAging, AgingData{Report: map[string]any{"bucket_order": []string{"current"}}}, december("EGP"))
	mustContain(t, "aging", text, "Nothing was owed.")
}

func TestEveryReportHasATitleAndTakesAnEmptyResult(t *testing.T) {
	for report := range builders {
		if Title(report) == "" {
			t.Errorf("%s has no title", report)
		}
		if _, err := Build(report, map[string]any{}, december("")); err != nil {
			t.Errorf("%s: %v", report, err)
		}
	}
	if _, err := Build("payroll", nil, Options{}); err == nil {
		t.Error("an unknown report was built")
	}
	_, text, _ := written(t, TaxSummary, map[string]any{"credit_note_tax": 14.0, "net_tax_liability": 5.0}, december("EGP"))
	mustContain(t, "tax", text, "Given back on credit notes | -14.00", "Net tax due | 5.00")
	_, text, _ = written(t, BalanceSheet, map[string]any{"is_balanced": false}, december("EGP"))
	mustContain(t, "balance sheet", text, "do not agree")
}
