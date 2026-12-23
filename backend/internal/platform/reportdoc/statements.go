package reportdoc

import (
	"encoding/json"
	"math"
	"strings"
)

// The statements are read as the lines the statement pages show, with the
// same names (web finance/lib/statementLines.ts).

type line struct {
	label string
	// path is where the figure stands in the statement; a line without one is
	// a heading.
	path string
	// strong lines are subtotals and totals.
	strong bool
	// optional lines are left out when they are zero.
	optional bool
	// minus lines are taken off what they stand under.
	minus bool
}

var profitLossLines = []line{
	{label: "Revenue"},
	{label: "Sales", path: "revenue.sales"},
	{label: "Service income", path: "revenue.service_income", optional: true},
	{label: "Other income", path: "revenue.other_income", optional: true},
	{label: "Total revenue", path: "total_revenue", strong: true},
	{label: "Cost of sales", path: "total_cogs"},
	{label: "Gross profit", path: "gross_profit", strong: true},
	{label: "Operating expenses"},
	{label: "Salaries & wages", path: "expenses.salaries", optional: true},
	{label: "Rent", path: "expenses.rent", optional: true},
	{label: "Utilities", path: "expenses.utilities", optional: true},
	{label: "Marketing", path: "expenses.marketing", optional: true},
	{label: "Depreciation", path: "expenses.depreciation", optional: true},
	{label: "Other expenses", path: "expenses.other", optional: true},
	{label: "Total operating expenses", path: "total_expenses", strong: true},
	{label: "Net profit", path: "net_profit", strong: true},
}

var balanceSheetLines = []line{
	{label: "Assets"},
	{label: "Cash & bank", path: "assets.current.cash"},
	{label: "Receivables", path: "assets.current.receivables"},
	{label: "Inventory", path: "assets.current.inventory", optional: true},
	{label: "Prepaid expenses", path: "assets.current.prepaid", optional: true},
	{label: "Other current assets", path: "assets.current.other", optional: true},
	{label: "Total current assets", path: "total_current_assets", strong: true},
	{label: "Property & equipment", path: "assets.fixed.property", optional: true},
	{label: "Accumulated depreciation", path: "assets.fixed.accumulated_depreciation", optional: true},
	{label: "Total fixed assets", path: "total_fixed_assets", strong: true, optional: true},
	{label: "Total assets", path: "total_assets", strong: true},
	{label: "Liabilities"},
	{label: "Payables", path: "liabilities.current.payables"},
	{label: "Accrued liabilities", path: "liabilities.current.accrued", optional: true},
	{label: "Other current liabilities", path: "liabilities.current.other", optional: true},
	{label: "Total current liabilities", path: "total_current_liabilities", strong: true},
	{label: "Long-term debt", path: "liabilities.long_term.long_term_debt", optional: true},
	{label: "Total liabilities", path: "total_liabilities", strong: true},
	{label: "Equity"},
	{label: "Capital", path: "equity.capital"},
	{label: "Retained earnings", path: "equity.retained_earnings"},
	{label: "Other equity", path: "equity.other", optional: true},
	{label: "Profit this fiscal year", path: "equity.current_year_profit"},
	{label: "Total equity", path: "total_equity", strong: true},
	{label: "Total liabilities and equity", path: "total_liabilities_and_equity", strong: true},
}

var cashFlowLines = []line{
	{label: "Operating activities"},
	{label: "Net income", path: "operating.net_income"},
	{label: "Depreciation", path: "operating.depreciation", optional: true},
	{label: "Change in receivables", path: "operating.receivables"},
	{label: "Change in inventory", path: "operating.inventory", optional: true},
	{label: "Change in payables", path: "operating.payables"},
	{label: "Other working capital", path: "operating.other_working_capital", optional: true},
	{label: "Cash from operations", path: "operating.total", strong: true},
	{label: "Investing activities"},
	{label: "Fixed assets", path: "investing.fixed_assets"},
	{label: "Cash from investing", path: "investing.total", strong: true},
	{label: "Financing activities"},
	{label: "Borrowing and repayments", path: "financing.debt"},
	{label: "Owner capital", path: "financing.equity"},
	{label: "Cash from financing", path: "financing.total", strong: true},
	{label: "Net change in cash", path: "net_cash_change", strong: true},
	{label: "Cash at the start", path: "opening_cash"},
	{label: "Cash at the end", path: "closing_cash", strong: true},
}

// taxLines are the tax return preview's (web finance/ui/TaxReturnPreview.tsx).
var taxLines = []line{
	{label: "Output tax"},
	{label: "On sales and invoices", path: "invoice_tax_collected"},
	{label: "Given back on credit notes", path: "credit_note_tax", minus: true},
	{label: "On deposits not invoiced yet", path: "deposit_tax", optional: true},
	{label: "Other journals", path: "other_output_tax", optional: true},
	{label: "Output tax", path: "output_tax_collected", strong: true},
	{label: "Input tax"},
	{label: "On bills and expenses", path: "invoice_tax_paid"},
	{label: "Other journals", path: "other_input_tax", optional: true},
	{label: "Input tax", path: "input_tax_paid", strong: true},
	{label: "Net tax due", path: "net_tax_liability", strong: true},
	{label: "Sales and purchases"},
	{label: "Taxable sales", path: "taxable_sales"},
	{label: "Exempt sales", path: "exempt_sales"},
	{label: "Taxable purchases", path: "taxable_purchases"},
	{label: "Exempt purchases", path: "exempt_purchases"},
}

func statement(lines []line) func([]byte, Options) (Document, error) {
	return func(raw []byte, _ Options) (Document, error) {
		var figures map[string]any
		if err := json.Unmarshal(raw, &figures); err != nil {
			return Document{}, err
		}
		d := Document{tables: []table{linesTable(lines, figures)}}
		if balanced, told := figures["is_balanced"].(bool); told && !balanced {
			d.notes = append(d.notes, "The two sides of this balance sheet do not agree. Open it in the app to see by how much and why.")
		}
		return d, nil
	}
}

func linesTable(lines []line, figures map[string]any) table {
	t := table{columns: []column{{"Line", text}, {"Amount", amount}}}
	for _, l := range lines {
		if l.path == "" {
			t.rows = append(t.rows, row{cells: []any{l.label, nil}, strong: true})
			continue
		}
		value := at(figures, l.path)
		if l.optional && math.Abs(value) < 0.0005 {
			continue
		}
		if l.minus && value != 0 {
			value = -value
		}
		t.rows = append(t.rows, row{cells: []any{l.label, value}, strong: l.strong})
	}
	return t
}

// at is the number at a dotted path, zero when there is none.
func at(figures map[string]any, path string) float64 {
	keys := strings.Split(path, ".")
	for _, key := range keys[:len(keys)-1] {
		figures, _ = figures[key].(map[string]any)
	}
	value, _ := figures[keys[len(keys)-1]].(float64)
	return value
}
