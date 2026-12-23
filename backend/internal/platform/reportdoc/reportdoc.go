// Package reportdoc turns the figures of a report function into something a
// person reads outside the ERP: tables in an email and the same tables as CSV
// files. It lays out figures and never computes one the report did not give.
package reportdoc

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// The reports that can be written.
const (
	Sales              = "sales"
	ProfitLoss         = "profit_loss"
	BalanceSheet       = "balance_sheet"
	CashFlow           = "cash_flow"
	TrialBalance       = "trial_balance"
	ReceivablesAging   = "ar_aging"
	PayablesAging      = "ap_aging"
	InventoryValuation = "inventory_valuation"
	LowStock           = "low_stock"
	TaxSummary         = "tax_summary"
	Transactions       = "transaction_report"
)

// Days says how a report uses its dates.
type Days int

const (
	// Span reports cover every day from the first to the last.
	Span Days = iota
	// AsOf reports stand at the end of the last day.
	AsOf
	// Live reports show the moment they are made.
	Live
)

type builder struct {
	title string
	days  Days
	build func(raw []byte, o Options) (Document, error)
}

var builders = map[string]builder{
	Sales:              {"Sales report", Span, buildSales},
	ProfitLoss:         {"Profit and loss", Span, statement(profitLossLines)},
	BalanceSheet:       {"Balance sheet", AsOf, statement(balanceSheetLines)},
	CashFlow:           {"Cash flow", Span, statement(cashFlowLines)},
	TrialBalance:       {"Trial balance", Span, buildTrialBalance},
	ReceivablesAging:   {"Receivables aging", AsOf, aging("Customer")},
	PayablesAging:      {"Payables aging", AsOf, aging("Supplier")},
	InventoryValuation: {"Stock value", Live, buildValuation},
	LowStock:           {"Low stock", Live, buildLowStock},
	TaxSummary:         {"Tax summary", Span, buildTaxSummary},
	Transactions:       {"Ledger transactions", Span, buildTransactions},
}

// Title is the report's name as people read it, "" for an unknown report.
func Title(report string) string { return builders[report].title }

// DaysOf says how the report uses its dates.
func DaysOf(report string) Days { return builders[report].days }

// Options are what the figures do not say about themselves.
type Options struct {
	// From and To are the first and last company day; At is the moment the
	// report was made, in the company's time zone.
	From, To time.Time
	At       time.Time
	// Currency is the company's, which every amount is in.
	Currency string
	// AgingLimits are the company's aging day limits.
	AgingLimits []int
}

type kind int

const (
	text kind = iota
	amount
	quantity
)

type column struct {
	label string
	kind  kind
}

type row struct {
	// cells are strings and float64s; nil is empty.
	cells  []any
	strong bool
}

type table struct {
	// title is empty on a document's only table.
	title   string
	columns []column
	rows    []row
	total   *row
}

type fact struct {
	label string
	kind  kind
	value any
}

// Document is a report ready to be written.
type Document struct {
	Title  string
	Period string

	facts    []fact
	tables   []table
	notes    []string
	empty    string
	currency string
	decimals int
}

// Build lays out the result of the report's function.
func Build(report string, result any, o Options) (Document, error) {
	b, ok := builders[report]
	if !ok {
		return Document{}, fmt.Errorf("reportdoc: unknown report %q", report)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return Document{}, fmt.Errorf("reportdoc: encode %s: %w", report, err)
	}
	d, err := b.build(raw, o)
	if err != nil {
		return Document{}, fmt.Errorf("reportdoc: read %s: %w", report, err)
	}
	d.Title, d.Period = b.title, period(b.days, o)
	d.currency, d.decimals = o.Currency, money.Decimals(o.Currency)
	return d, nil
}

const dayLayout = "2 Jan 2006"

func period(days Days, o Options) string {
	switch {
	case days == Live:
		return "At " + o.At.Format(dayLayout+", 15:04")
	case days == AsOf:
		return "Up to " + o.To.Format(dayLayout)
	case o.From.Equal(o.To):
		return o.From.Format(dayLayout)
	default:
		return o.From.Format(dayLayout) + " to " + o.To.Format(dayLayout)
	}
}

const incompleteNote = "The report stopped early because it has too many rows. Open it in the app to narrow it down."
