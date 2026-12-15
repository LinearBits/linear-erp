package service

import (
	"encoding/json"
	"fmt"
)

// assistantTopic is one thing the assistant can look up: a registered
// read-only ERP function and the inputs the model may set on it.
//
// The model sets only the inputs listed in properties. Anything else it sends
// (a tenant or company id above all) is dropped before the function runs: the
// function reads the workspace and company of the signed-in user.
type assistantTopic struct {
	// name is what the model calls the lookup; function the ERP function it runs.
	name, function string
	// title names the lookup on screen ("Receivables aging").
	title string
	// description tells the model what the lookup returns and when to use it.
	description string
	properties  map[string]any
	required    []string
}

func dayInput(description string) map[string]any {
	return map[string]any{"type": "string", "description": description + " Format YYYY-MM-DD."}
}

func wholeInput(description string, low, high int) map[string]any {
	return map[string]any{"type": "integer", "minimum": low, "maximum": high, "description": description}
}

func flagInput(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func numberInput(description string, low, high float64) map[string]any {
	return map[string]any{"type": "number", "minimum": low, "maximum": high, "description": description}
}

func window(what string) map[string]any {
	return map[string]any{
		"date_from": dayInput("First day of the period " + what + "."),
		"date_to":   dayInput("Last day of the period " + what + "."),
	}
}

// assistantTopics is everything the assistant may look up. Each entry names a
// read-only function; ERPAccess decides per caller which of them are offered.
var assistantTopics = []assistantTopic{
	{
		name: "profit_and_loss", function: "getProfitLoss", title: "Profit and loss",
		description: "The income statement for a period from the posted ledger: revenue, cost of sales, expenses and net profit, by account. Use it for questions about profit, margin, revenue or spending over a period.",
		properties:  window("the statement covers"), required: []string{"date_from", "date_to"},
	},
	{
		name: "balance_sheet", function: "getBalanceSheet", title: "Balance sheet",
		description: "Assets, liabilities and equity by account as of one day, from the posted ledger. Use it for what the company owns and owes on a date.",
		properties:  map[string]any{"date_to": dayInput("The day the balances are as of.")}, required: []string{"date_to"},
	},
	{
		name: "cash_flow", function: "getCashFlow", title: "Cash flow statement",
		description: "Cash received and paid over a past period, from the posted ledger, by operating, investing and financing activity. For where cash went; for where cash is heading use cash_forecast.",
		properties:  window("the statement covers"), required: []string{"date_from", "date_to"},
	},
	{
		name: "cash_forecast", function: "getCashForecast", title: "Cash forecast",
		description: "The cash position projected week by week: cash and bank balances today, plus customer invoices when they fall due, less supplier bills when they fall due, with the lowest week and any shortfall. Use it for runway, upcoming shortfalls and what-if questions about late customers.",
		properties: map[string]any{
			"weeks":                      wholeInput("Weeks to project. Leave out for 13.", 1, 26),
			"collection_slip_days":       wholeInput("Assume every customer pays this many days after the due day. Leave out for on time.", 0, 120),
			"overdue_collection_percent": numberInput("Share of already overdue receivables to count on, in percent. Leave out for all of it.", 0, 100),
		},
	},
	{
		name: "receivables_aging", function: "getARAgingReport", title: "Receivables aging",
		description: "What customers owe, by customer and by how long it has been due (current, 1-30, 31-60, 61-90, over 90 days). Use it for totals owed and how old the debt is; for whom to chase first use collections_worklist.",
		properties:  map[string]any{"date_to": dayInput("The day to age the debt as of. Leave out for today.")},
	},
	{
		name: "payables_aging", function: "getAPAgingReport", title: "Payables aging",
		description: "What the company owes suppliers, by supplier and by how long it has been due. Use it for upcoming and overdue supplier payments.",
		properties:  map[string]any{"date_to": dayInput("The day to age the bills as of. Leave out for today.")},
	},
	{
		name: "collections_worklist", function: "getCollectionsWorklist", title: "Collections worklist",
		description: "Customers with invoices past due, ranked by how much money has waited how long, each with its collection stage, contact details, credit limit standing and oldest overdue invoices. Use it for whom to chase for payment and in what order.",
		properties:  map[string]any{"limit": wholeInput("How many customers to list, heaviest first. Leave out for 50.", 1, 200)},
	},
	{
		name: "budget_vs_actual", function: "getBudgetVsActual", title: "Budget against actual",
		description: "Budgeted and actual amounts by account for a fiscal year, with the variance. Use it for over- and under-spending against budget.",
		properties:  map[string]any{"fiscal_year": wholeInput("The fiscal year, four digits. Leave out for the current year.", 1000, 9999)},
	},
	{
		name: "tax_summary", function: "getTaxSummary", title: "Tax summary",
		description: "Output tax collected and input tax paid over a period, and the net tax due, from the ledger. Use it for sales tax or VAT questions.",
		properties:  window("the summary covers"), required: []string{"date_from", "date_to"},
	},
	{
		name: "sales_analytics", function: "getSalesAnalytics", title: "Sales analytics",
		description: "Sales over a period: totals, returns and net, and the sales by day, payment method, cashier, product and category. Use it for how sales are going, trends, best sellers and comparisons between periods (call it once per period).",
		properties: map[string]any{
			"date_from":     dayInput("First day of the period."),
			"date_to":       dayInput("Last day of the period."),
			"product_limit": wholeInput("How many products to list, best sellers first. Leave out for 20.", 1, 200),
		},
		required: []string{"date_from", "date_to"},
	},
	{
		name: "customer_insights", function: "getCustomerInsights", title: "Customer insights",
		description: "The customer base scored on how recently, how often and how much each customer bought: segments, the best customers, customers late against their own buying rhythm (churn risk) and how concentrated the takings are. Use it for who the best customers are, who is slipping away and whom to win back.",
		properties: map[string]any{
			"days":  wholeInput("Length of the window ending today, in days. Leave out for 365.", 30, 730),
			"limit": wholeInput("How many customers each list holds. Leave out for 25.", 1, 100),
		},
	},
	{
		name: "low_stock", function: "getLowStockItems", title: "Low stock",
		description: "Stock items at or below their reorder level, with the quantity on hand, and the count of all such items. Use it for what is running out now; for what to order and when use replenishment_plan.",
		properties: map[string]any{
			"limit":      wholeInput("How many items to list. Leave out for 10.", 1, 500),
			"by_product": map[string]any{"type": "boolean", "description": "One row per product instead of one per variant."},
		},
	},
	{
		name: "inventory_valuation", function: "getInventoryValuation", title: "Inventory valuation",
		description: "The value of the stock on hand at cost, by product. Use it for how much money is tied up in stock and in which products.",
		properties:  map[string]any{},
	},
	{
		name: "replenishment_plan", function: "planReplenishment", title: "Replenishment plan",
		description: "What to order and when, from the published demand forecasts: per product the stock on hand and on order, the safety stock and reorder point, the day stock runs out, the quantity to order and how urgent it is. Use it for purchasing decisions and stock-out risk.",
		properties: map[string]any{
			"service_level": numberInput("Chance of not running out during a supply cycle, in percent. Leave out for 95.", 50, 99.9),
			"review_days":   wholeInput("Days between stock reviews. Leave out for 7.", 1, 90),
			"cycle_days":    wholeInput("Days of demand one order should cover. Leave out for 30.", 1, 365),
		},
	},
	{
		name: "purchase_order_metrics", function: "getPurchaseOrderMetrics", title: "Purchase order totals",
		description: "How many purchase orders there are, how many are approved and pending, and their amounts by currency. Use it for the size of the purchasing pipeline.",
		properties:  map[string]any{},
	},
	{
		name: "bill_matching", function: "getBillMatching", title: "Bill matching",
		description: "Open supplier bills held against the goods receipt each is for: what was billed against what was received at the ordered prices, line by line, with the bills that charge for more than arrived, or above the ordered price, first. Use it for which supplier bills to query before they are paid.",
		properties: map[string]any{
			"only_exceptions": flagInput("Leave out the bills that match."),
			"limit":           wholeInput("How many bills to list, those most in need of a look first. Leave out for 100.", 1, 500),
		},
	},
	{
		name: "supplier_scorecards", function: "getVendorScorecards", title: "Supplier scorecards",
		description: "Each supplier scored over a window: the share of the ordered quantity received by the promised day and received at all, how late the late deliveries were, the share of billed lines charged at the ordered price, inspection results, what was ordered, and a grade A to D. Use it for which suppliers deliver late, short or dear.",
		properties: map[string]any{
			"days":  wholeInput("Days to look back. Leave out for 180.", 30, 730),
			"limit": wholeInput("How many suppliers to list, the lowest score first. Leave out for 50.", 1, 200),
		},
	},
	{
		name: "ledger_review", function: "getLedgerAnomalies", title: "Ledger review",
		description: "Posted journals of a window that are worth a second look: entered by hand twice, far above what an account usually takes, entered long after the day they are dated, or pairing accounts never used together; with a first-digit test of the amounts. A journal listed is a question, not an error. Use it before a period is closed, or when asked what looks odd in the books.",
		properties: map[string]any{
			"days":  wholeInput("Days to look back. Leave out for 90.", 30, 365),
			"limit": wholeInput("How many journals to list, the most pressing first. Leave out for 100.", 1, 500),
		},
	},
	{
		name: "order_promising", function: "getOrderPromising", title: "Order promising",
		description: "Open sales orders held against stock and the purchase orders on their way: which orders cannot be filled on their delivery day and when stock arrives for them, and per product what is held, what open orders will take, what is arriving and what is still free to promise to a new order, day by day. Use it for whether an order will ship on time and how much of a product can still be promised.",
		properties:  map[string]any{"limit": wholeInput("How many products to list, those that fall short first. Leave out for 50.", 1, 200)},
	},
}

// payload keeps the inputs the topic lists and drops everything else,
// including nulls: the function decodes its payload strictly.
func (t assistantTopic) payload(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for key, value := range input {
		if _, listed := t.properties[key]; listed && value != nil {
			out[key] = value
		}
	}
	return out
}

// lookupResultBudget is the most a lookup's result may take, in bytes of
// JSON. A longer result has its lists cut.
const lookupResultBudget = 16 * 1024

// fitJSON renders a function's result within budget bytes of JSON. A result
// that is too long has its lists cut to their first items, each cut list
// ending with a note of how many items were left out, so the model knows the
// figures in it are partial. The second result reports whether anything was
// cut.
func fitJSON(value any, budget int) (string, bool) {
	raw, err := json.Marshal(value)
	if err != nil {
		return `{"note":"the result could not be read"}`, true
	}
	if len(raw) <= budget {
		return string(raw), false
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return `{"note":"the result could not be read"}`, true
	}
	for _, keep := range []int{40, 20, 10, 5, 2} {
		cut, err := json.Marshal(cutLists(generic, keep))
		if err == nil && len(cut) <= budget {
			return string(cut), true
		}
	}
	return `{"note":"the result is too long to read here; ask for a shorter period or a smaller list"}`, true
}

// cutLists returns value with every list longer than keep cut to its first
// keep items and a closing note.
func cutLists(value any, keep int) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = cutLists(item, keep)
		}
		return out
	case []any:
		shown := typed
		if len(shown) > keep {
			shown = shown[:keep]
		}
		out := make([]any, 0, len(shown)+1)
		for _, item := range shown {
			out = append(out, cutLists(item, keep))
		}
		if left := len(typed) - len(shown); left > 0 {
			out = append(out, map[string]any{"note": fmt.Sprintf("%d more not shown", left)})
		}
		return out
	default:
		return value
	}
}

// Lookup describes one thing the assistant can look up: the read-only ERP
// function it runs and the inputs the model may set, each with its JSON type.
type Lookup struct {
	Name, Function string
	Inputs         map[string]string
}

// Lookups lists everything the assistant may look up, for the composition
// root's check that each one still matches the function it names.
func Lookups() []Lookup {
	out := make([]Lookup, 0, len(assistantTopics))
	for _, topic := range assistantTopics {
		inputs := make(map[string]string, len(topic.properties))
		for name, schema := range topic.properties {
			kind, _ := schema.(map[string]any)["type"].(string)
			inputs[name] = kind
		}
		out = append(out, Lookup{Name: topic.name, Function: topic.function, Inputs: inputs})
	}
	return out
}
